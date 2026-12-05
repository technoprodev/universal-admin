"""The sample for universaladmin.dev/try ("Open a sample shop"): Kopi Shop,
a small coffee chain, made to show what the admin does with an ordinary
database. Links between tables, a linking table, choices, yes/no, dates,
columns unique together (an order lists each product once), a secret column, a counter, framework tables; enough rows that search,
filters and paging mean something. The same file every time (fixed seed).

    python3 try/sample.py site/try/sample.db
"""
import random
import unicodedata
import sqlite3
import sys
from datetime import date, datetime, timedelta

out = sys.argv[1]
random.seed(7)
db = sqlite3.connect(out)
db.executescript("""
PRAGMA foreign_keys = ON;
CREATE TABLE outlets (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  city TEXT NOT NULL,
  phone_number TEXT,
  opened_on DATE
);
CREATE TABLE memberships (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  discount_percent INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE customers (
  id INTEGER PRIMARY KEY,
  email TEXT NOT NULL UNIQUE,
  full_name TEXT NOT NULL,
  phone_number TEXT,
  outlet_id INTEGER REFERENCES outlets(id),
  membership_id INTEGER REFERENCES memberships(id),
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'banned')),
  newsletter BOOLEAN NOT NULL DEFAULT 0,
  born_on DATE,
  password_digest TEXT,
  orders_count INTEGER NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL
);
CREATE TABLE products (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  category TEXT NOT NULL CHECK (category IN ('coffee', 'tea', 'pastry', 'beans')),
  price DECIMAL(10, 2) NOT NULL,
  in_stock BOOLEAN NOT NULL DEFAULT 1,
  description TEXT
);
CREATE TABLE orders (
  id INTEGER PRIMARY KEY,
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  outlet_id INTEGER NOT NULL REFERENCES outlets(id),
  status TEXT NOT NULL DEFAULT 'placed' CHECK (status IN ('placed', 'paid', 'refunded')),
  total DECIMAL(10, 2) NOT NULL,
  note TEXT,
  placed_at DATETIME NOT NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL
);
CREATE TABLE order_items (
  id INTEGER PRIMARY KEY,
  order_id INTEGER NOT NULL REFERENCES orders(id),
  product_id INTEGER NOT NULL REFERENCES products(id),
  quantity INTEGER NOT NULL,
  unit_price DECIMAL(10, 2) NOT NULL,
  UNIQUE (order_id, product_id) -- one line per product in an order: its quantity says how many
);
CREATE TABLE tags (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL UNIQUE
);
CREATE TABLE customer_tags (
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  tag_id INTEGER NOT NULL REFERENCES tags(id),
  PRIMARY KEY (customer_id, tag_id)
);
CREATE TABLE schema_migrations (version TEXT PRIMARY KEY);
""")

outlets = [("Downtown", "Jakarta"), ("Airport", "Tangerang"), ("Harbour", "Jakarta"), ("Campus", "Depok"), ("Old Town", "Bandung")]
for i, (name, city) in enumerate(outlets, 1):
    db.execute("INSERT INTO outlets VALUES (?, ?, ?, ?, ?)", (i, name, city, f"+62 21 555 01{i:02d}", (date(2019, 3, 1) + timedelta(days=210 * i)).isoformat()))

for i, (name, pct) in enumerate([("Bronze", 0), ("Silver", 5), ("Gold", 10)], 1):
    db.execute("INSERT INTO memberships VALUES (?, ?, ?)", (i, name, pct))

products = [
    ("Kopi susu", "coffee", 28000), ("Americano", "coffee", 25000), ("Flat white", "coffee", 32000), ("Cappuccino", "coffee", 32000),
    ("Latte", "coffee", 33000), ("Cold brew", "coffee", 35000), ("Affogato", "coffee", 38000), ("Espresso", "coffee", 20000),
    ("Teh tarik", "tea", 22000), ("Jasmine tea", "tea", 20000), ("Matcha latte", "tea", 36000), ("Lemon tea", "tea", 22000),
    ("Butter croissant", "pastry", 27000), ("Pain au chocolat", "pastry", 30000), ("Banana bread", "pastry", 25000), ("Kaya toast", "pastry", 24000),
    ("Gayo beans 250 g", "beans", 120000), ("Toraja beans 250 g", "beans", 135000), ("Kintamani beans 250 g", "beans", 125000), ("House blend 1 kg", "beans", 380000),
]
for i, (name, cat, price) in enumerate(products, 1):
    db.execute("INSERT INTO products VALUES (?, ?, ?, ?, ?, ?)", (i, name, cat, price, 0 if i in (7, 18) else 1, None if i % 3 else f"{name}, made fresh every morning."))

for i, name in enumerate(["Regular", "Office order", "Wholesale", "Student", "Birthday this month"], 1):
    db.execute("INSERT INTO tags VALUES (?, ?)", (i, name))

ascii_ = lambda w: unicodedata.normalize("NFKD", w).encode("ascii", "ignore").decode().lower().replace(" ", "")
# People from around the world, each name whole (first and last from the same place).
people = ['Ana Pereira', 'Mateo García', 'Yuki Tanaka', 'Priya Sharma', 'Lars Eriksson', 'Fatima Benali', 'Fandy Pradana', 'Wei Chen', 'Olga Ivanova', 'Kofi Mensah', 'Sofia Rossi', 'Diego Hernández', 'Hana Kim', 'Leila Rahimi', 'Lucas Silva', 'Ingrid Hansen', 'Omar Haddad', 'Mei Lin', 'Tendai Moyo', 'Amara Okafor', 'Noah Cohen', 'Aisha Rahman', 'Kai Becker', 'Zara Ahmed', 'Elena Popescu', 'Aroha Ngata', 'Carlos Mendoza', 'Nadia Petrova', 'Samuel Mwangi', 'Linh Nguyen']
now = datetime(2026, 12, 1, 9, 0, 0)
stamp = lambda d: d.strftime("%Y-%m-%d %H:%M:%S")
customers = []
for i in range(1, 161):
    fn, ln = people[(i * 7) % len(people)].split(' ', 1)
    created = now - timedelta(days=random.randint(1, 900), minutes=random.randint(0, 1440))
    customers.append(i)
    db.execute(
        "INSERT INTO customers VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?)",
        (
            i, f"{ascii_(fn)}.{ascii_(ln)}{i}@example.com", f"{fn} {ln}",
            None if i % 4 == 0 else f"+62 812 {1000 + i * 37 % 9000:04d} {i * 911 % 10000:04d}",
            None if i % 9 == 0 else 1 + i % len(outlets),
            None if i % 3 == 0 else 1 + (i * 5) % 3,
            "banned" if i % 37 == 0 else "paused" if i % 11 == 0 else "active",
            1 if i % 2 else 0,
            None if i % 5 == 0 else (date(1975, 1, 1) + timedelta(days=(i * 173) % 11000)).isoformat(),
            "$2a$12$" + "".join(random.choice("abcdefghijklmnopqrstuvwxyz0123456789") for _ in range(53)),
            stamp(created), stamp(created + timedelta(days=random.randint(0, 30))),
        ),
    )
    for t in range(1, 6):
        if (i + t) % 7 == 0:
            db.execute("INSERT INTO customer_tags VALUES (?, ?)", (i, t))

order_id, item_id = 0, 0
for _ in range(900):
    order_id += 1
    c = random.choice(customers)
    placed = now - timedelta(days=random.randint(0, 400), minutes=random.randint(0, 1440))
    lines = []
    for pid in random.sample(range(1, len(products) + 1), random.randint(1, 4)):
        lines.append((pid, random.choice([1, 1, 1, 2, 2, 3]), products[pid - 1][2]))
    total = sum(q * p for _, q, p in lines)
    status = "refunded" if order_id % 41 == 0 else "placed" if placed > now - timedelta(days=2) else "paid"
    note = random.choice([None, None, None, None, "Less sugar", "Oat milk please", "For pickup at 8", "Extra hot"])
    db.execute("INSERT INTO orders VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)", (order_id, c, 1 + random.randrange(len(outlets)), status, total, note, stamp(placed), stamp(placed), stamp(placed)))
    for pid, qty, price in lines:
        item_id += 1
        db.execute("INSERT INTO order_items VALUES (?, ?, ?, ?, ?)", (item_id, order_id, pid, qty, price))

db.execute("UPDATE customers SET orders_count = (SELECT count(*) FROM orders WHERE orders.customer_id = customers.id)")
db.executemany("INSERT INTO schema_migrations VALUES (?)", [("20240101000000",), ("20240315093000",), ("20250610120000",)])
db.commit()
db.execute("VACUUM")
db.close()
print("sample", out)
