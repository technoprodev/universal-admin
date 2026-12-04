"""Samples shaped like real framework apps, for the guides on
universaladmin.dev (/rails/, /laravel/, /django/) and their "Open it in your
browser" links (/try/?sample=rails). Each follows its framework's own
conventions: its bookkeeping tables, how it names keys and timestamps,
where it does or doesn't declare foreign keys. Same files every time.

    python3 try/frameworks.py site/try/samples
"""
import os
import random
import sqlite3
import sys
from datetime import datetime, timedelta

out = sys.argv[1]
os.makedirs(out, exist_ok=True)
now = datetime(2026, 12, 1, 9, 0, 0)
stamp = lambda d: d.strftime("%Y-%m-%d %H:%M:%S")
people = ['Ana Pereira', 'Mateo García', 'Yuki Tanaka', 'Priya Sharma', 'Lars Eriksson', 'Fatima Benali', 'Fandy Pradana', 'Wei Chen', 'Olga Ivanova', 'Kofi Mensah', 'Sofia Rossi', 'Diego Hernández']  # from around the world


def fresh(name):
    path = os.path.join(out, name)
    if os.path.exists(path):
        os.remove(path)
    db = sqlite3.connect(path)
    db.execute("PRAGMA foreign_keys = ON")
    return db


def done(db):
    db.commit()
    db.execute("VACUUM")
    db.close()


def rails():
    """A small marketplace, as `rails new` with SQLite makes it: no foreign
    keys declared (the models say belongs_to), password_digest from
    has_secure_password, a counter cache, a polymorphic comment."""
    random.seed(11)
    db = fresh("rails-marketplace.db")
    db.executescript("""
    CREATE TABLE schema_migrations (version varchar NOT NULL PRIMARY KEY);
    CREATE TABLE ar_internal_metadata (key varchar NOT NULL PRIMARY KEY, value varchar, created_at datetime(6) NOT NULL, updated_at datetime(6) NOT NULL);
    CREATE TABLE users (id integer PRIMARY KEY AUTOINCREMENT NOT NULL, email_address varchar NOT NULL, name varchar NOT NULL, password_digest varchar NOT NULL, admin boolean DEFAULT 0 NOT NULL, created_at datetime(6) NOT NULL, updated_at datetime(6) NOT NULL);
    CREATE UNIQUE INDEX index_users_on_email_address ON users (email_address);
    CREATE TABLE stores (id integer PRIMARY KEY AUTOINCREMENT NOT NULL, user_id integer NOT NULL, name varchar NOT NULL, slug varchar NOT NULL, products_count integer DEFAULT 0 NOT NULL, created_at datetime(6) NOT NULL, updated_at datetime(6) NOT NULL);
    CREATE INDEX index_stores_on_user_id ON stores (user_id);
    CREATE TABLE products (id integer PRIMARY KEY AUTOINCREMENT NOT NULL, store_id integer NOT NULL, title varchar NOT NULL, description text, price decimal(10,2) NOT NULL, status varchar DEFAULT 'draft' NOT NULL, reviews_count integer DEFAULT 0 NOT NULL, published_at datetime(6), created_at datetime(6) NOT NULL, updated_at datetime(6) NOT NULL);
    CREATE INDEX index_products_on_store_id ON products (store_id);
    CREATE TABLE reviews (id integer PRIMARY KEY AUTOINCREMENT NOT NULL, product_id integer NOT NULL, user_id integer NOT NULL, rating integer NOT NULL, body text, created_at datetime(6) NOT NULL, updated_at datetime(6) NOT NULL);
    CREATE TABLE comments (id integer PRIMARY KEY AUTOINCREMENT NOT NULL, commentable_type varchar NOT NULL, commentable_id integer NOT NULL, user_id integer NOT NULL, body text NOT NULL, created_at datetime(6) NOT NULL, updated_at datetime(6) NOT NULL);
    """)
    db.executemany("INSERT INTO schema_migrations VALUES (?)", [("20260101120000",), ("20260102090000",), ("20260210143000",), ("20260305101500",)])
    db.execute("INSERT INTO ar_internal_metadata VALUES ('environment', 'development', ?, ?)", (stamp(now), stamp(now)))
    for i, n in enumerate(people, 1):
        t = now - timedelta(days=400 - i * 20)
        db.execute("INSERT INTO users VALUES (?, ?, ?, ?, ?, ?, ?)", (i, n.split()[0].lower() + "@example.com", n, "$2a$12$" + "x" * 53, 1 if i == 1 else 0, stamp(t), stamp(t)))
    stores = ["Batik Corner", "Kopi Beans Co", "Rattan House", "Tenun Studio"]
    for i, s in enumerate(stores, 1):
        db.execute("INSERT INTO stores VALUES (?, ?, ?, ?, 0, ?, ?)", (i, i + 1, s, s.lower().replace(" ", "-"), stamp(now - timedelta(days=300 - i)), stamp(now)))
    things = ["Scarf", "Tote bag", "Table runner", "Coffee beans 250 g", "Drip set", "Basket", "Lamp shade", "Placemats", "Cushion cover", "Wall hanging"]
    pid = 0
    for s in range(1, len(stores) + 1):
        for k in range(8):
            pid += 1
            status = ["draft", "published", "published", "published", "archived"][pid % 5]
            t = now - timedelta(days=random.randint(5, 250))
            db.execute("INSERT INTO products VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?, ?)", (pid, s, f"{stores[s-1].split()[0]} {things[(pid * 3) % len(things)]}", None if pid % 3 else "Handmade in small batches.", 75000 + pid * 12500, status, stamp(t) if status == "published" else None, stamp(t), stamp(t)))
    for r in range(1, 61):
        p = random.randint(1, pid)
        t = now - timedelta(days=random.randint(0, 200))
        db.execute("INSERT INTO reviews VALUES (?, ?, ?, ?, ?, ?, ?)", (r, p, random.randint(1, len(people)), random.choice([3, 4, 4, 5, 5, 5]), random.choice([None, "Lovely.", "Arrived quickly.", "Better than the photos."]), stamp(t), stamp(t)))
    for c in range(1, 25):
        kind, target = ("Product", random.randint(1, pid)) if c % 3 else ("Review", random.randint(1, 60))
        t = now - timedelta(days=random.randint(0, 120))
        db.execute("INSERT INTO comments VALUES (?, ?, ?, ?, ?, ?, ?)", (c, kind, target, random.randint(1, len(people)), random.choice(["Is this in stock?", "Thanks!", "Ships to Bali?", "Agreed."]), stamp(t), stamp(t)))
    db.execute("UPDATE stores SET products_count = (SELECT count(*) FROM products WHERE store_id = stores.id)")
    db.execute("UPDATE products SET reviews_count = (SELECT count(*) FROM reviews WHERE product_id = products.id)")
    done(db)


def laravel():
    """A blog, as a Laravel 11 app's default SQLite database makes it:
    foreignId()->constrained() keys, the users table with remember_token,
    the framework's own tables, and a pivot table."""
    random.seed(12)
    db = fresh("laravel-blog.db")
    db.executescript("""
    CREATE TABLE migrations (id integer PRIMARY KEY AUTOINCREMENT NOT NULL, migration varchar NOT NULL, batch integer NOT NULL);
    CREATE TABLE users (id integer PRIMARY KEY AUTOINCREMENT NOT NULL, name varchar NOT NULL, email varchar NOT NULL, email_verified_at datetime, password varchar NOT NULL, remember_token varchar, created_at datetime, updated_at datetime);
    CREATE UNIQUE INDEX users_email_unique ON users (email);
    CREATE TABLE password_reset_tokens (email varchar NOT NULL PRIMARY KEY, token varchar NOT NULL, created_at datetime);
    CREATE TABLE sessions (id varchar NOT NULL PRIMARY KEY, user_id integer, ip_address varchar, user_agent text, payload text NOT NULL, last_activity integer NOT NULL);
    CREATE TABLE cache (key varchar NOT NULL PRIMARY KEY, value text NOT NULL, expiration integer NOT NULL);
    CREATE TABLE cache_locks (key varchar NOT NULL PRIMARY KEY, owner varchar NOT NULL, expiration integer NOT NULL);
    CREATE TABLE jobs (id integer PRIMARY KEY AUTOINCREMENT NOT NULL, queue varchar NOT NULL, payload text NOT NULL, attempts integer NOT NULL, reserved_at integer, available_at integer NOT NULL, created_at integer NOT NULL);
    CREATE TABLE failed_jobs (id integer PRIMARY KEY AUTOINCREMENT NOT NULL, uuid varchar NOT NULL, connection text NOT NULL, queue text NOT NULL, payload text NOT NULL, exception text NOT NULL, failed_at datetime DEFAULT CURRENT_TIMESTAMP NOT NULL);
    CREATE TABLE categories (id integer PRIMARY KEY AUTOINCREMENT NOT NULL, name varchar NOT NULL, slug varchar NOT NULL, created_at datetime, updated_at datetime);
    CREATE TABLE posts (id integer PRIMARY KEY AUTOINCREMENT NOT NULL, user_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE, title varchar NOT NULL, slug varchar NOT NULL, body text NOT NULL, status varchar CHECK (status IN ('draft', 'published')) DEFAULT 'draft' NOT NULL, published_at datetime, created_at datetime, updated_at datetime);
    CREATE TABLE category_post (category_id integer NOT NULL REFERENCES categories(id) ON DELETE CASCADE, post_id integer NOT NULL REFERENCES posts(id) ON DELETE CASCADE, PRIMARY KEY (category_id, post_id));
    CREATE TABLE comments (id integer PRIMARY KEY AUTOINCREMENT NOT NULL, post_id integer NOT NULL REFERENCES posts(id) ON DELETE CASCADE, user_id integer REFERENCES users(id), body text NOT NULL, approved tinyint(1) DEFAULT 0 NOT NULL, created_at datetime, updated_at datetime);
    """)
    for i, m in enumerate(["0001_01_01_000000_create_users_table", "0001_01_01_000001_create_cache_table", "0001_01_01_000002_create_jobs_table", "2026_01_10_120000_create_posts_table", "2026_01_10_120100_create_categories_table", "2026_02_02_090000_create_comments_table"], 1):
        db.execute("INSERT INTO migrations VALUES (?, ?, ?)", (i, m, 1 if i < 4 else 2))
    for i, n in enumerate(people[:8], 1):
        t = now - timedelta(days=500 - i * 30)
        db.execute("INSERT INTO users VALUES (?, ?, ?, ?, ?, ?, ?, ?)", (i, n, n.split()[0].lower() + "@example.com", stamp(t) if i % 3 else None, "$2y$12$" + "y" * 53, None if i % 2 else "r" * 60, stamp(t), stamp(t)))
    for i, c in enumerate(["News", "Guides", "Releases", "Stories", "Events"], 1):
        db.execute("INSERT INTO categories VALUES (?, ?, ?, ?, ?)", (i, c, c.lower(), stamp(now), stamp(now)))
    titles = ["Hello world", "Our first release", "How we deploy", "A week in Bandung", "Five tips for slow mornings", "What's new in March", "Behind the scenes", "Meetup recap", "Writing better changelogs", "Why we picked SQLite"]
    pid = 0
    for k in range(30):
        pid += 1
        title = titles[k % len(titles)] + ("" if k < len(titles) else f" ({k // len(titles) + 1})")
        status = "published" if k % 4 else "draft"
        t = now - timedelta(days=random.randint(1, 300))
        db.execute("INSERT INTO posts VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)", (pid, 1 + k % 8, title, title.lower().replace(" ", "-").replace("'", ""), "Lorem ipsum, in plain words.", status, stamp(t) if status == "published" else None, stamp(t), stamp(t)))
        for c in {1 + k % 5, 1 + (k * 2) % 5}:
            db.execute("INSERT INTO category_post VALUES (?, ?)", (c, pid))
    for c in range(1, 71):
        t = now - timedelta(days=random.randint(0, 200))
        db.execute("INSERT INTO comments VALUES (?, ?, ?, ?, ?, ?, ?)", (c, random.randint(1, pid), None if c % 6 == 0 else random.randint(1, 8), random.choice(["Great read.", "Thanks for this!", "Typo in the second paragraph.", "More like this please."]), 1 if c % 3 else 0, stamp(t), stamp(t)))
    db.execute("INSERT INTO sessions VALUES ('Xb3k9', 1, '127.0.0.1', 'Mozilla/5.0', 'YTo0OntzOjY6Il90b2tlbiI7fQ==', 1764579600)")
    done(db)


def django():
    """The polls app from Django's tutorial, with the tables `migrate`
    creates: auth_user, django_migrations and the rest, foreign keys
    declared, names as app_model."""
    random.seed(13)
    db = fresh("django-polls.db")
    db.executescript("""
    CREATE TABLE django_migrations (id integer NOT NULL PRIMARY KEY AUTOINCREMENT, app varchar(255) NOT NULL, name varchar(255) NOT NULL, applied datetime NOT NULL);
    CREATE TABLE django_content_type (id integer NOT NULL PRIMARY KEY AUTOINCREMENT, app_label varchar(100) NOT NULL, model varchar(100) NOT NULL);
    CREATE TABLE auth_permission (id integer NOT NULL PRIMARY KEY AUTOINCREMENT, content_type_id integer NOT NULL REFERENCES django_content_type (id) DEFERRABLE INITIALLY DEFERRED, codename varchar(100) NOT NULL, name varchar(255) NOT NULL);
    CREATE TABLE auth_group (id integer NOT NULL PRIMARY KEY AUTOINCREMENT, name varchar(150) NOT NULL UNIQUE);
    CREATE TABLE auth_user (id integer NOT NULL PRIMARY KEY AUTOINCREMENT, password varchar(128) NOT NULL, last_login datetime NULL, is_superuser bool NOT NULL, username varchar(150) NOT NULL UNIQUE, last_name varchar(150) NOT NULL, email varchar(254) NOT NULL, is_staff bool NOT NULL, is_active bool NOT NULL, date_joined datetime NOT NULL, first_name varchar(150) NOT NULL);
    CREATE TABLE django_session (session_key varchar(40) NOT NULL PRIMARY KEY, session_data text NOT NULL, expire_date datetime NOT NULL);
    CREATE TABLE django_admin_log (id integer NOT NULL PRIMARY KEY AUTOINCREMENT, object_id text NULL, object_repr varchar(200) NOT NULL, action_flag smallint unsigned NOT NULL, change_message text NOT NULL, content_type_id integer NULL REFERENCES django_content_type (id) DEFERRABLE INITIALLY DEFERRED, user_id integer NOT NULL REFERENCES auth_user (id) DEFERRABLE INITIALLY DEFERRED, action_time datetime NOT NULL);
    CREATE TABLE polls_question (id integer NOT NULL PRIMARY KEY AUTOINCREMENT, question_text varchar(200) NOT NULL, pub_date datetime NOT NULL);
    CREATE TABLE polls_choice (id integer NOT NULL PRIMARY KEY AUTOINCREMENT, choice_text varchar(200) NOT NULL, votes integer NOT NULL, question_id bigint NOT NULL REFERENCES polls_question (id) DEFERRABLE INITIALLY DEFERRED);
    CREATE INDEX polls_choice_question_id ON polls_choice (question_id);
    """)
    for i, (app, name) in enumerate([("contenttypes", "0001_initial"), ("auth", "0001_initial"), ("admin", "0001_initial"), ("sessions", "0001_initial"), ("polls", "0001_initial"), ("polls", "0002_choice_votes")], 1):
        db.execute("INSERT INTO django_migrations VALUES (?, ?, ?, ?)", (i, app, name, stamp(now - timedelta(days=90 - i))))
    for i, (app, model) in enumerate([("admin", "logentry"), ("auth", "permission"), ("auth", "group"), ("auth", "user"), ("contenttypes", "contenttype"), ("sessions", "session"), ("polls", "question"), ("polls", "choice")], 1):
        db.execute("INSERT INTO django_content_type VALUES (?, ?, ?)", (i, app, model))
        for j, verb in enumerate(["add", "change", "delete", "view"]):
            db.execute("INSERT INTO auth_permission (content_type_id, codename, name) VALUES (?, ?, ?)", (i, f"{verb}_{model}", f"Can {verb} {model}"))
    db.execute("INSERT INTO auth_group (name) VALUES ('Editors')")
    for i, n in enumerate(people[:6], 1):
        fn, ln = n.split()
        db.execute("INSERT INTO auth_user VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", (i, "pbkdf2_sha256$870000$" + "z" * 66, stamp(now - timedelta(days=i)) if i % 2 else None, 1 if i == 1 else 0, fn.lower(), ln, fn.lower() + "@example.com", 1 if i < 3 else 0, 1, stamp(now - timedelta(days=200 - i * 10)), fn))
    questions = ["What's new?", "Best time for the team lunch?", "Tabs or spaces?", "Which city for the offsite?", "Favourite coffee?", "Should we ship on Fridays?"]
    choices = [["Not much", "The sky", "Just hacking again"], ["11:30", "12:00", "12:30"], ["Tabs", "Spaces", "Whatever the formatter says"], ["Bandung", "Yogyakarta", "Bali"], ["Kopi susu", "Flat white", "Tea, sorry"], ["Yes", "No", "Only small things"]]
    cid = 0
    for q, text in enumerate(questions, 1):
        db.execute("INSERT INTO polls_question VALUES (?, ?, ?)", (q, text, stamp(now - timedelta(days=60 - q * 8))))
        for c in choices[q - 1]:
            cid += 1
            db.execute("INSERT INTO polls_choice VALUES (?, ?, ?, ?)", (cid, c, random.randint(0, 40), q))
    db.execute("INSERT INTO django_admin_log (object_id, object_repr, action_flag, change_message, content_type_id, user_id, action_time) VALUES ('1', 'What''s new?', 1, '[{\"added\": {}}]', 7, 1, ?)", (stamp(now - timedelta(days=50)),))
    done(db)


rails()
laravel()
django()
print("framework samples in", out)
