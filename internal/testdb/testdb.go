// Package testdb gives tests a fresh copy of the same small shop database on
// every engine that is available. SQLite always is; MySQL, Postgres and SQL
// Server join when UA_TEST_MYSQL, UA_TEST_POSTGRES and UA_TEST_SQLSERVER
// hold their URLs (see scripts/test.sh, which starts them).
package testdb

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/db"
)

type Engine struct {
	Name string
	URL  string
}

// Engines lists the engines to test against.
func Engines(t *testing.T) []Engine {
	out := []Engine{{Name: "sqlite", URL: "sqlite:" + filepath.Join(t.TempDir(), "shop.db")}}
	if u := os.Getenv("UA_TEST_MYSQL"); u != "" {
		out = append(out, Engine{Name: "mysql", URL: u})
	}
	if u := os.Getenv("UA_TEST_POSTGRES"); u != "" {
		out = append(out, Engine{Name: "postgres", URL: u})
	}
	if u := os.Getenv("UA_TEST_SQLSERVER"); u != "" {
		out = append(out, Engine{Name: "sqlserver", URL: u})
	}
	return out
}

// Open connects to the engine and loads the shop fixture, dropping whatever
// an earlier run left behind.
func Open(t *testing.T, e Engine) *db.DB {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, e.URL)
	if err != nil {
		t.Fatalf("%s: %v", e.Name, err)
	}
	t.Cleanup(func() { d.Close() })
	if err := Load(ctx, d); err != nil {
		t.Fatalf("%s %v", e.Name, err)
	}
	return d
}

// Load replaces the shop fixture's tables in d with fresh ones.
func Load(ctx context.Context, d *db.DB) error {
	for _, stmt := range statements(fixtures[d.Driver]) {
		if _, err := d.SQL.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("fixture: %w\n%s", err, stmt)
		}
	}
	return nil
}

func statements(script string) []string {
	var out []string
	for _, s := range strings.Split(script, ";\n") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// ReaderAccount is the limited account the MySQL, Postgres and SQL Server
// fixtures make.
const ReaderAccount, ReaderPassword = "ua_reader", "reader-pass"

// Every engine gets the same tables and rows:
//
//	outlets 1 Downtown (Jakarta), 2 Airport (Bandung), 3 Harbor (Jakarta)
//	memberships 1 Bronze, 2 Gold
//	customers 1 ana@x.com (outlet 1, Gold, active), 2 budi@x.com (outlet 2, Bronze, banned), 3 cici@x.com (no outlet, active)
//	orders 1 by ana 100.50, 2 by ana 20.00 referred by budi, 3 by budi 5.25
//	tags + customer_tags (many-to-many, composite key), audit_log (no key)
//	tags is Rails-shaped: created_at/updated_at NOT NULL with no default,
//	a counter (uses_count), a secret (api_token) and parent_id without a
//	foreign key; schema_migrations is a framework's bookkeeping table
//	MySQL, Postgres and SQL Server also get an account, ua_reader (password
//	reader-pass), that may read customers and outlets, change customers,
//	and nothing else: the tests of logging in with database accounts.
const drop = `
DROP TABLE IF EXISTS customer_tags;
DROP TABLE IF EXISTS tags;
DROP TABLE IF EXISTS orders;
DROP TABLE IF EXISTS customers;
DROP TABLE IF EXISTS memberships;
DROP TABLE IF EXISTS outlets;
DROP TABLE IF EXISTS audit_log;
DROP TABLE IF EXISTS settings;
DROP TABLE IF EXISTS schema_migrations;
`

const rows = `
INSERT INTO outlets (id, name, city) VALUES (1, 'Downtown', 'Jakarta'), (2, 'Airport', 'Bandung'), (3, 'Harbor', 'Jakarta');
INSERT INTO memberships (id, title, tier) VALUES (1, 'Bronze', 1), (2, 'Gold', 3);
INSERT INTO customers (id, email, outlet_id, membership_id, status, vip, notes, joined_on) VALUES
  (1, 'ana@x.com', 1, 2, 'active', TRUE, 'likes tea', '2024-01-15'),
  (2, 'budi@x.com', 2, 1, 'banned', FALSE, NULL, '2024-03-02'),
  (3, 'cici@x.com', NULL, NULL, 'active', FALSE, NULL, '2024-06-30');
INSERT INTO orders (id, customer_id, referrer_id, total) VALUES (1, 1, NULL, 100.50), (2, 1, 2, 20.00), (3, 2, NULL, 5.25);
INSERT INTO tags (id, name, parent_id, uses_count, api_token, created_at, updated_at) VALUES
  (1, 'wholesale', NULL, 2, 'tok-1', '2024-01-01 10:00:00', '2024-01-01 10:00:00'),
  (2, 'online', 1, 1, 'tok-2', '2024-01-02 10:00:00', '2024-01-02 10:00:00');
INSERT INTO schema_migrations (version) VALUES ('20240101000000');
INSERT INTO customer_tags (customer_id, tag_id) VALUES (1, 1), (1, 2), (2, 2);
INSERT INTO audit_log (message) VALUES ('started');
INSERT INTO settings (name, value) VALUES ('currency', 'IDR'), ('timezone', 'Asia/Jakarta');
`

var fixtures = map[string]string{
	"sqlite": drop + `
CREATE TABLE outlets (id INTEGER PRIMARY KEY, name VARCHAR(100) NOT NULL, city TEXT, logo BLOB);
CREATE TABLE memberships (id INTEGER PRIMARY KEY, title VARCHAR(50) NOT NULL, tier INTEGER NOT NULL DEFAULT 1);
CREATE TABLE customers (
  id INTEGER PRIMARY KEY,
  email VARCHAR(200) NOT NULL UNIQUE,
  outlet_id INTEGER REFERENCES outlets(id),
  membership_id INTEGER REFERENCES memberships,
  status VARCHAR(20) NOT NULL DEFAULT 'active',
  vip BOOLEAN NOT NULL DEFAULT 0,
  notes CLOB,
  joined_on DATE,
  created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE orders (
  id INTEGER PRIMARY KEY,
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  referrer_id INTEGER REFERENCES customers(id),
  total DECIMAL(10,2) NOT NULL
);
CREATE TABLE tags (id INTEGER PRIMARY KEY, name VARCHAR(50) NOT NULL, parent_id INTEGER, uses_count INTEGER NOT NULL DEFAULT 0, api_token VARCHAR(64), created_at DATETIME NOT NULL, updated_at DATETIME NOT NULL);
CREATE TABLE schema_migrations (version VARCHAR(255) PRIMARY KEY);
CREATE TABLE customer_tags (
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  tag_id INTEGER NOT NULL REFERENCES tags(id),
  PRIMARY KEY (customer_id, tag_id)
);
CREATE TABLE audit_log (message TEXT NOT NULL);
CREATE TABLE settings (name VARCHAR(50) NOT NULL UNIQUE, value TEXT);
` + rows,

	"mysql": drop + `
CREATE TABLE outlets (id INT AUTO_INCREMENT PRIMARY KEY, name VARCHAR(100) NOT NULL, city VARCHAR(100), logo LONGBLOB);
CREATE TABLE memberships (id INT AUTO_INCREMENT PRIMARY KEY, title VARCHAR(50) NOT NULL, tier INT NOT NULL DEFAULT 1);
CREATE TABLE customers (
  id INT AUTO_INCREMENT PRIMARY KEY,
  email VARCHAR(200) NOT NULL UNIQUE,
  outlet_id INT NULL,
  membership_id INT NULL,
  status ENUM('active', 'banned') NOT NULL DEFAULT 'active',
  vip TINYINT(1) NOT NULL DEFAULT 0,
  notes TEXT COMMENT 'Anything staff should know',
  joined_on DATE,
  created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (outlet_id) REFERENCES outlets(id),
  FOREIGN KEY (membership_id) REFERENCES memberships(id)
) COMMENT='People who buy';
CREATE TABLE orders (
  id INT AUTO_INCREMENT PRIMARY KEY,
  customer_id INT NOT NULL,
  referrer_id INT NULL,
  total DECIMAL(10,2) NOT NULL,
  FOREIGN KEY (customer_id) REFERENCES customers(id),
  FOREIGN KEY (referrer_id) REFERENCES customers(id)
);
CREATE TABLE tags (id INT AUTO_INCREMENT PRIMARY KEY, name VARCHAR(50) NOT NULL, parent_id INT NULL, uses_count INT NOT NULL DEFAULT 0, api_token VARCHAR(64) NULL, created_at DATETIME NOT NULL, updated_at DATETIME NOT NULL);
CREATE TABLE schema_migrations (version VARCHAR(255) PRIMARY KEY);
CREATE TABLE customer_tags (
  customer_id INT NOT NULL,
  tag_id INT NOT NULL,
  PRIMARY KEY (customer_id, tag_id),
  FOREIGN KEY (customer_id) REFERENCES customers(id),
  FOREIGN KEY (tag_id) REFERENCES tags(id)
);
CREATE TABLE audit_log (message TEXT NOT NULL);
CREATE TABLE settings (name VARCHAR(50) NOT NULL UNIQUE, value TEXT);
` + rows + `
DROP USER IF EXISTS 'ua_reader'@'%';
CREATE USER 'ua_reader'@'%' IDENTIFIED BY 'reader-pass';
GRANT SELECT ON customers TO 'ua_reader'@'%';
GRANT SELECT ON outlets TO 'ua_reader'@'%';
GRANT UPDATE ON customers TO 'ua_reader'@'%';
`,

	"postgres": drop + `
DROP TYPE IF EXISTS customer_status;
CREATE TYPE customer_status AS ENUM ('active', 'banned');
CREATE TABLE outlets (id SERIAL PRIMARY KEY, name VARCHAR(100) NOT NULL, city TEXT, logo BYTEA);
CREATE TABLE memberships (id INTEGER GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY, title VARCHAR(50) NOT NULL, tier INTEGER NOT NULL DEFAULT 1);
CREATE TABLE customers (
  id SERIAL PRIMARY KEY,
  email VARCHAR(200) NOT NULL UNIQUE,
  outlet_id INTEGER REFERENCES outlets(id),
  membership_id INTEGER REFERENCES memberships(id),
  status customer_status NOT NULL DEFAULT 'active',
  vip BOOLEAN NOT NULL DEFAULT FALSE,
  notes TEXT,
  joined_on DATE,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE orders (
  id SERIAL PRIMARY KEY,
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  referrer_id INTEGER REFERENCES customers(id),
  total NUMERIC(10,2) NOT NULL
);
CREATE TABLE tags (id SERIAL PRIMARY KEY, name VARCHAR(50) NOT NULL, parent_id INTEGER, uses_count INTEGER NOT NULL DEFAULT 0, api_token VARCHAR(64), created_at TIMESTAMP NOT NULL, updated_at TIMESTAMP NOT NULL);
CREATE TABLE schema_migrations (version VARCHAR(255) PRIMARY KEY);
CREATE TABLE customer_tags (
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  tag_id INTEGER NOT NULL REFERENCES tags(id),
  PRIMARY KEY (customer_id, tag_id)
);
CREATE TABLE audit_log (message TEXT NOT NULL);
CREATE TABLE settings (name VARCHAR(50) NOT NULL UNIQUE, value TEXT);
COMMENT ON COLUMN customers.notes IS 'Anything staff should know';
COMMENT ON TABLE customers IS 'People who buy';
` + rows + `
SELECT setval('outlets_id_seq', 3);
SELECT setval(pg_get_serial_sequence('memberships', 'id'), 2);
SELECT setval('customers_id_seq', 3);
SELECT setval('orders_id_seq', 3);
SELECT setval('tags_id_seq', 2);
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'ua_reader') THEN CREATE ROLE ua_reader LOGIN PASSWORD 'reader-pass'; END IF; END $$;
GRANT USAGE ON SCHEMA public TO ua_reader;
GRANT SELECT ON customers, outlets TO ua_reader;
GRANT UPDATE ON customers TO ua_reader;
`,

	// SQL Server: identity columns take the fixture's own ids only with
	// IDENTITY_INSERT on, which holds for one session, so each such insert
	// is one statement with it (statements split at ";\n").
	"sqlserver": drop + `
CREATE TABLE outlets (id INT IDENTITY PRIMARY KEY, name NVARCHAR(100) NOT NULL, city NVARCHAR(100), logo VARBINARY(MAX));
CREATE TABLE memberships (id INT IDENTITY PRIMARY KEY, title NVARCHAR(50) NOT NULL, tier INT NOT NULL DEFAULT 1);
CREATE TABLE customers (
  id INT IDENTITY PRIMARY KEY,
  email NVARCHAR(200) NOT NULL UNIQUE,
  outlet_id INT NULL REFERENCES outlets(id),
  membership_id INT NULL REFERENCES memberships(id),
  status NVARCHAR(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'banned')),
  vip BIT NOT NULL DEFAULT 0,
  notes NVARCHAR(MAX),
  joined_on DATE,
  created_at DATETIME2 DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE orders (
  id INT IDENTITY PRIMARY KEY,
  customer_id INT NOT NULL REFERENCES customers(id),
  referrer_id INT NULL REFERENCES customers(id),
  total DECIMAL(10,2) NOT NULL
);
CREATE TABLE tags (id INT IDENTITY PRIMARY KEY, name NVARCHAR(50) NOT NULL, parent_id INT NULL, uses_count INT NOT NULL DEFAULT 0, api_token NVARCHAR(64) NULL, created_at DATETIME2 NOT NULL, updated_at DATETIME2 NOT NULL);
CREATE TABLE schema_migrations (version NVARCHAR(255) PRIMARY KEY);
CREATE TABLE customer_tags (
  customer_id INT NOT NULL REFERENCES customers(id),
  tag_id INT NOT NULL REFERENCES tags(id),
  PRIMARY KEY (customer_id, tag_id)
);
CREATE TABLE audit_log (message NVARCHAR(MAX) NOT NULL);
CREATE TABLE settings (name NVARCHAR(50) NOT NULL UNIQUE, value NVARCHAR(MAX));
EXEC sp_addextendedproperty 'MS_Description', 'People who buy', 'SCHEMA', 'dbo', 'TABLE', 'customers';
EXEC sp_addextendedproperty 'MS_Description', 'Anything staff should know', 'SCHEMA', 'dbo', 'TABLE', 'customers', 'COLUMN', 'notes';
SET IDENTITY_INSERT outlets ON; INSERT INTO outlets (id, name, city) VALUES (1, 'Downtown', 'Jakarta'), (2, 'Airport', 'Bandung'), (3, 'Harbor', 'Jakarta'); SET IDENTITY_INSERT outlets OFF;
SET IDENTITY_INSERT memberships ON; INSERT INTO memberships (id, title, tier) VALUES (1, 'Bronze', 1), (2, 'Gold', 3); SET IDENTITY_INSERT memberships OFF;
SET IDENTITY_INSERT customers ON; INSERT INTO customers (id, email, outlet_id, membership_id, status, vip, notes, joined_on) VALUES (1, 'ana@x.com', 1, 2, 'active', 1, 'likes tea', '2024-01-15'), (2, 'budi@x.com', 2, 1, 'banned', 0, NULL, '2024-03-02'), (3, 'cici@x.com', NULL, NULL, 'active', 0, NULL, '2024-06-30'); SET IDENTITY_INSERT customers OFF;
SET IDENTITY_INSERT orders ON; INSERT INTO orders (id, customer_id, referrer_id, total) VALUES (1, 1, NULL, 100.50), (2, 1, 2, 20.00), (3, 2, NULL, 5.25); SET IDENTITY_INSERT orders OFF;
SET IDENTITY_INSERT tags ON; INSERT INTO tags (id, name, parent_id, uses_count, api_token, created_at, updated_at) VALUES (1, 'wholesale', NULL, 2, 'tok-1', '2024-01-01 10:00:00', '2024-01-01 10:00:00'), (2, 'online', 1, 1, 'tok-2', '2024-01-02 10:00:00', '2024-01-02 10:00:00'); SET IDENTITY_INSERT tags OFF;
INSERT INTO schema_migrations (version) VALUES ('20240101000000');
INSERT INTO customer_tags (customer_id, tag_id) VALUES (1, 1), (1, 2), (2, 2);
INSERT INTO audit_log (message) VALUES ('started');
INSERT INTO settings (name, value) VALUES ('currency', 'IDR'), ('timezone', 'Asia/Jakarta');
IF EXISTS (SELECT 1 FROM sys.database_principals WHERE name = 'ua_reader') DROP USER ua_reader;
IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = 'ua_reader') CREATE LOGIN ua_reader WITH PASSWORD = 'reader-pass', CHECK_POLICY = OFF;
CREATE USER ua_reader FOR LOGIN ua_reader;
GRANT SELECT ON customers TO ua_reader;
GRANT SELECT ON outlets TO ua_reader;
GRANT UPDATE ON customers TO ua_reader;
`,
}
