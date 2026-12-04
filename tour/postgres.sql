-- The tour: a small agency that runs projects, made to use everything
-- Universal Admin does, so it can be reviewed by hand at every level of
-- setup (scripts/tour.sh). Every Postgres type, every rule worked out from
-- names, every kind of link, a table without a key, one with one column,
-- framework tables, a row rule and a group account, with normal, empty and
-- edge-case rows. Loading it starts over: tables are dropped and made again.
--
-- The accounts are demo accounts with public passwords, for a database on
-- your own machine only:
--   tour_owner / tour-owner   owns the tables and may create accounts
--   tour_ana   / tour-ana     in the tour_staff group: views most tables, edits tasks, sees only assigned tasks
--   tour_budi  / tour-budi    views teams, and only three columns of members

SET client_min_messages = warning;

-- Accounts belong to the whole server, so they're made only when missing.
DO $$ BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'tour_owner') THEN CREATE ROLE tour_owner; END IF;
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'tour_staff') THEN CREATE ROLE tour_staff; END IF;
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'tour_ana') THEN CREATE ROLE tour_ana; END IF;
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'tour_budi') THEN CREATE ROLE tour_budi; END IF;
END $$;
ALTER ROLE tour_owner WITH LOGIN CREATEROLE NOSUPERUSER PASSWORD 'tour-owner';
ALTER ROLE tour_staff WITH NOLOGIN;
ALTER ROLE tour_ana WITH LOGIN NOSUPERUSER PASSWORD 'tour-ana';
ALTER ROLE tour_budi WITH LOGIN NOSUPERUSER PASSWORD 'tour-budi';
GRANT tour_staff TO tour_ana;
GRANT ALL ON SCHEMA public TO tour_owner;
GRANT USAGE ON SCHEMA public TO tour_staff, tour_budi;

-- From here on the tables are made by, and belong to, tour_owner.
SET ROLE tour_owner;

DROP TABLE IF EXISTS every_type, every_column_type, kitchen_sink, tasks, project_members, projects, members, teams, activity_log, notes, schema_migrations, ar_internal_metadata CASCADE;
DROP TYPE IF EXISTS member_status, task_state CASCADE;

CREATE TYPE member_status AS ENUM ('active', 'invited', 'left');
CREATE TYPE task_state AS ENUM ('todo', 'doing', 'done');

CREATE TABLE teams (
  id SERIAL PRIMARY KEY,
  name VARCHAR(80) NOT NULL,
  city TEXT
);

CREATE TABLE members (
  id SERIAL PRIMARY KEY,
  email VARCHAR(200) NOT NULL UNIQUE,
  full_name VARCHAR(120) NOT NULL,
  phone_number VARCHAR(30),
  avatar_url TEXT,
  bio TEXT,
  status member_status NOT NULL DEFAULT 'active',
  team_id INTEGER,                                -- no foreign key: linked by its name
  referred_by_id INTEGER REFERENCES members(id),  -- links to its own table
  sign_in_count INTEGER NOT NULL DEFAULT 0,       -- a counter: read-only
  avatar_processing BOOLEAN NOT NULL DEFAULT FALSE, -- a bookkeeping flag
  password_digest VARCHAR(100),                   -- looks secret: hidden
  api_token VARCHAR(64),                          -- looks secret: hidden
  settings JSONB,
  born_on DATE,
  created_at TIMESTAMP NOT NULL DEFAULT now(),
  updated_at TIMESTAMP NOT NULL DEFAULT now()
);

CREATE TABLE projects (
  id SERIAL PRIMARY KEY,
  title VARCHAR(120) NOT NULL,
  team_id INTEGER NOT NULL REFERENCES teams(id),
  owner_id INTEGER NOT NULL REFERENCES members(id),  -- two links to one table
  reviewer_id INTEGER REFERENCES members(id),
  budget NUMERIC(12,2),
  starts_on DATE,
  ends_on DATE,
  created_at TIMESTAMP NOT NULL DEFAULT now(),
  updated_at TIMESTAMP NOT NULL DEFAULT now()
);

-- A linking table: two links and nothing of its own.
CREATE TABLE project_members (
  id SERIAL PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES projects(id),
  member_id INTEGER NOT NULL REFERENCES members(id),
  created_at TIMESTAMP NOT NULL DEFAULT now()
);

CREATE TABLE tasks (
  id SERIAL PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES projects(id),
  assignee_id INTEGER REFERENCES members(id),
  title TEXT NOT NULL,
  state task_state NOT NULL DEFAULT 'todo',
  hours NUMERIC(6,2),
  due_at TIMESTAMPTZ,
  created_at TIMESTAMP NOT NULL DEFAULT now(),
  updated_at TIMESTAMP NOT NULL DEFAULT now()
);

-- The kitchen sink: every type Postgres has that the admin reads, plus a few it reads as
-- plain text (an array, an interval, xml).
CREATE TABLE kitchen_sink (
  id SERIAL PRIMARY KEY,
  a_varchar VARCHAR(50),
  a_char CHAR(3),
  a_text TEXT,
  a_uuid UUID,
  an_inet INET,
  a_cidr CIDR,
  a_macaddr MACADDR,
  a_smallint SMALLINT,
  an_integer INTEGER,
  a_bigint BIGINT,
  a_numeric NUMERIC(14,4),
  a_real REAL,
  a_double DOUBLE PRECISION,
  a_money MONEY,
  a_boolean BOOLEAN,
  a_date DATE,
  a_timestamp TIMESTAMP,
  a_timestamptz TIMESTAMPTZ,
  a_time TIME,
  a_timetz TIMETZ,
  an_enum task_state,
  a_json JSON,
  a_jsonb JSONB,
  a_bytea BYTEA,
  an_int_array INTEGER[],
  an_interval INTERVAL,
  an_xml XML
);

-- No key: rows can be viewed and added, not changed.
CREATE TABLE activity_log (
  happened_at TIMESTAMP NOT NULL DEFAULT now(),
  message TEXT NOT NULL
);

-- One column, no key.
CREATE TABLE notes (body TEXT);

-- Framework bookkeeping: hidden.
CREATE TABLE schema_migrations (version VARCHAR(255) PRIMARY KEY);
CREATE TABLE ar_internal_metadata (key VARCHAR(255) PRIMARY KEY, value VARCHAR(255), created_at TIMESTAMP NOT NULL, updated_at TIMESTAMP NOT NULL);

-- Data. Fixed, so a review can say "Jakarta has 4 projects".
INSERT INTO teams (name, city) VALUES ('Design', 'Jakarta'), ('Engineering', 'Bandung'), ('Marketing', 'Jakarta'), ('Remote', NULL);

INSERT INTO members (email, full_name, phone_number, avatar_url, bio, status, team_id, referred_by_id, sign_in_count, avatar_processing, password_digest, api_token, settings, born_on, created_at, updated_at)
SELECT
  lower(n) || '@tour.example',
  n || ' ' || (ARRAY['Pereira', 'García', 'Tanaka', 'Sharma', 'Eriksson', 'Benali', 'Pradana', 'Chen', 'Ivanova', 'Mensah', 'Rossi', 'Hernández', 'Kim', 'Rahimi', 'Silva', 'Hansen', 'Haddad', 'Lin', 'Moyo', 'Okafor', 'Cohen', 'Rahman', 'Becker', 'Ahmed'])[i],  -- people from around the world; the maker, Fandy Pradana, is number 7
  CASE WHEN i % 3 = 0 THEN NULL ELSE '+62 812 ' || lpad((1000 + i * 37)::text, 4, '0') || ' ' || lpad((i * 911 % 10000)::text, 4, '0') END,
  CASE WHEN i % 4 = 0 THEN NULL ELSE 'https://i.pravatar.cc/120?u=' || lower(n) END,
  CASE WHEN i % 5 = 0 THEN NULL ELSE n || ' works on ' || (ARRAY['brand', 'mobile apps', 'campaigns', 'research'])[1 + i % 4] || '.' END,
  (ARRAY['active', 'active', 'active', 'invited', 'left']::member_status[])[1 + i % 5],
  CASE WHEN i % 7 = 0 THEN NULL ELSE 1 + i % 4 END,
  CASE WHEN i > 3 THEN 1 + i % 3 ELSE NULL END,
  i * 13 % 200,
  i % 9 = 0,
  '$2a$12$' || md5(n),
  CASE WHEN i % 2 = 0 THEN md5('token' || n) ELSE NULL END,
  CASE WHEN i % 3 = 0 THEN NULL ELSE jsonb_build_object('theme', (ARRAY['light', 'dark'])[1 + i % 2], 'digest', i % 2 = 0, 'tags', jsonb_build_array('a', 'b')) END,
  DATE '1985-01-01' + (i * 397 % 9000),
  TIMESTAMP '2026-01-05 08:00' + (i * interval '9 days 3 hours'),
  TIMESTAMP '2026-11-20 09:00' + (i * interval '3 hours')
FROM unnest(ARRAY['Ana', 'Mateo', 'Yuki', 'Priya', 'Lars', 'Fatima', 'Fandy', 'Wei', 'Olga', 'Kofi', 'Sofia', 'Diego', 'Hana', 'Leila', 'Lucas', 'Ingrid', 'Omar', 'Mei', 'Tendai', 'Amara', 'Noah', 'Aisha', 'Kai', 'Zara']) WITH ORDINALITY AS t(n, ord) CROSS JOIN LATERAL (SELECT ord::int AS i) AS x;

-- Edge cases among the people: a very long name and bio, letters from
-- other scripts, and someone with almost nothing filled in.
INSERT INTO members (email, full_name, bio, status, settings) VALUES
  ('long.name@tour.example', 'Maria Fernanda de los Santos Rodríguez-Hernández van der Berg', repeat('A very long biography that keeps going. ', 60), 'active', '{"nested": {"deeper": {"deepest": [1, 2, {"x": null}]}}, "quote": "she said \"hi\""}'),
  ('rūta@tour.example', 'Rūta Žemaitė 🍵 陈美玲', 'Emoji, accents and CJK in one row: ✓ — “quotes” and ‘apostrophes’.', 'invited', '{}'),
  ('bare@tour.example', 'Bare Minimum', NULL, 'left', NULL);


INSERT INTO projects (title, team_id, owner_id, reviewer_id, budget, starts_on, ends_on, created_at)
SELECT
  (ARRAY['Website refresh', 'Mobile app', 'Spring campaign', 'Data warehouse', 'Brand book', 'Onboarding flow'])[1 + i % 6] || ' ' || (2025 + i / 6),  -- each name once: 6 names, a year apart
  1 + i % 4,
  1 + i % 24,
  CASE WHEN i % 4 = 0 THEN NULL ELSE 1 + (i * 5) % 24 END,
  CASE WHEN i % 5 = 0 THEN NULL ELSE round((15000 + i * 7321.37)::numeric, 2) END,
  DATE '2026-01-01' + i * 17,
  CASE WHEN i % 3 = 0 THEN NULL ELSE DATE '2026-01-01' + i * 17 + 60 END,
  TIMESTAMP '2026-01-02 10:00' + i * interval '11 days'
FROM generate_series(1, 14) AS i;

INSERT INTO project_members (project_id, member_id)
SELECT 1 + i % 14, 1 + (i * 7) % 24 FROM generate_series(1, 40) AS i;

INSERT INTO tasks (project_id, assignee_id, title, state, hours, due_at, created_at, updated_at)
SELECT
  1 + i % 14,
  CASE WHEN i % 6 = 0 THEN NULL ELSE 1 + (i * 3) % 24 END,
  (ARRAY['Draft', 'Review', 'Ship', 'Fix', 'Test', 'Write up'])[1 + i % 6] || ' ' || (ARRAY['homepage', 'checkout', 'emails', 'icons', 'API', 'reports'])[1 + (i / 6) % 6],
  (ARRAY['todo', 'doing', 'done', 'done']::task_state[])[1 + i % 4],
  CASE WHEN i % 5 = 0 THEN NULL ELSE round((0.5 + i * 0.75)::numeric, 2) END,
  CASE WHEN i % 4 = 0 THEN NULL ELSE TIMESTAMPTZ '2026-11-25 17:00+07' + i * interval '19 hours' END,
  date_trunc('hour', now()) - (131 - i) * interval '13 hours',  -- always in the past, the newest last
  -- changed some time after it was made, never in the future, in no order
  date_trunc('hour', now()) - (131 - i) * interval '13 hours' + ((i * 7919) % ((131 - i) * 780)) * interval '1 minute'
FROM generate_series(1, 130) AS i;

INSERT INTO kitchen_sink (a_varchar, a_char, a_text, a_uuid, an_inet, a_cidr, a_macaddr, a_smallint, an_integer, a_bigint, a_numeric, a_real, a_double, a_money, a_boolean, a_date, a_timestamp, a_timestamptz, a_time, a_timetz, an_enum, a_json, a_jsonb, a_bytea, an_int_array, an_interval, an_xml) VALUES
  -- An ordinary row.
  ('hello', 'abc', 'Some longer text.', '6f1f1c2e-9c3a-4a7b-8e2d-1a2b3c4d5e6f', '192.168.1.10', '10.0.0.0/8', '08:00:2b:01:02:03', 12, 34567, 9876543210, 1234.5678, 3.25, 2.718281828, 19.99, TRUE, '2026-11-20', '2026-11-20 18:30:16', '2026-11-20 18:30:16+07', '18:30:16', '18:30:16+07', 'doing', '{"a": 1}', '{"b": [1, 2]}', '\x48656c6c6f', '{1,2,3}', '3 days 04:05:06', '<note>hi</note>'),
  -- Nothing at all.
  (NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
  -- The edges: limits, negatives, zero, other scripts, midnight, a leap day.
  (repeat('x', 50), '   ', 'Rūta Žemaitė 🍵 陈美玲 — “quotes”, new' || chr(10) || 'line', '00000000-0000-0000-0000-000000000000', '::1', '2001:db8::/32', 'ff:ff:ff:ff:ff:ff', -32768, 0, 9223372036854775807, -0.0001, -1.5e-7, 1e300, -1234.56, FALSE, '2024-02-29', '1999-12-31 23:59:59', '2000-01-01 00:00:00+00', '00:00:00', '23:59:59-05', 'todo', '[]', '{"deep": {"er": {"est": null}}}', '\x', '{}', '-1 year', '<a><b/></a>');

INSERT INTO activity_log (happened_at, message)
SELECT TIMESTAMP '2026-11-01 08:00' + i * interval '7 hours', (ARRAY['Signed in', 'Changed a task', 'Added a project', 'Exported a report'])[1 + i % 4] || ' (#' || i || ')'
FROM generate_series(1, 60) AS i;

INSERT INTO notes (body) VALUES ('The office is closed on Friday.'), (NULL), ('Remember to water the plants.');
INSERT INTO schema_migrations (version) VALUES ('20260101000000'), ('20260301000000');
INSERT INTO ar_internal_metadata VALUES ('environment', 'tour', now(), now());

-- Rights. tour_staff (and so tour_ana) reads most tables, edits tasks, and
-- by a row rule sees only tasks someone is assigned to; tour_budi reads
-- teams and three columns of members.
GRANT SELECT ON teams, members, projects, project_members, tasks, notes TO tour_staff;
GRANT UPDATE ON tasks TO tour_staff;
GRANT SELECT ON teams TO tour_budi;
GRANT SELECT (id, email, full_name) ON members TO tour_budi;
ALTER TABLE tasks ENABLE ROW LEVEL SECURITY;
CREATE POLICY assigned_only ON tasks FOR ALL TO tour_staff USING (assignee_id IS NOT NULL);

RESET ROLE;
