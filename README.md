# Universal Admin

A config-driven admin panel. Define your tables and columns in `config.php`, and get a complete admin UI instantly. No boilerplate, no framework, no repetitive CRUD code.

**The problem:** You need an admin interface. Database tools (Adminer, phpMyAdmin) are too raw for end users. Custom admin panels take days and produce repetitive code. Universal Admin sits in the middle: define a schema once, get a fully functional UI with filtering, pagination, FK resolution, and bulk operations.

**Who it's for:**
- Internal tools where non-technical staff manage data
- Startup MVPs that need an admin panel in hours, not days
- Client projects needing a quick content management interface
- Side projects where you're tired of rebuilding the same admin UI

**What it is and isn't:**
- It IS a config-driven admin panel with a real UI, safe validated API, and zero repetitive code
- It IS NOT a dashboard, analytics tool, ORM, or replacement for complex business logic workflows

---

## Requirements

| Component  | Minimum | Notes |
|------------|---------|-------|
| PHP        | 7.4     | |
| Node.js    | 18      | For development only |
| MySQL      | 5.7     | Only if using `type: mysql` |
| PostgreSQL | 10      | Only if using `type: pgsql` |
| SQLite     | 3       | Only if using `type: sqlite` |

One PHP extension per driver you use:

| Driver     | Extension    | Install (Ubuntu/Debian)        |
|------------|--------------|--------------------------------|
| MySQL      | `pdo_mysql`  | `sudo apt install php-mysql`   |
| PostgreSQL | `pdo_pgsql`  | `sudo apt install php-pgsql`   |
| SQLite     | `pdo_sqlite` | `sudo apt install php-sqlite3` |

```bash
php -m | grep -i pdo   # check what's loaded
```

---

## Deploy

Download the latest release, drop these three files into any folder your web server can reach:

```
dist/
├── index.html
├── api.php
└── config.php    # you create this, see Configuration
```

No build step, no npm, no `.htaccess`. PHP serves everything from the same folder. Routing uses hashes (`#/table/users`) so the server never needs to know about frontend routes.

---

## Repo Structure

```
universal-admin/
├── src/                   # Vue 3 frontend source
│   ├── main.js
│   ├── App.vue
│   └── components/
├── api/                   # PHP backend source
│   ├── api.php
│   ├── core.php
│   └── db/
│       └── db.php
├── tests/                 # test suite (never deploy)
│   ├── test.php
│   ├── run-tests.sh       # ./tests/run-tests.sh [sqlite|mysql|pgsql]
│   └── docker-compose.yml # spins up MySQL and PostgreSQL for testing
├── scripts/               # build helpers
│   ├── copy-php.js        # copies PHP source to dist/ for dev
│   └── build-php.js       # merges PHP source into single dist/api.php
├── config.example.php     # copy to dist/config.php and edit
├── dist/                  # gitignored, build output, deploy this folder
│   ├── index.html         # Vite build output
│   ├── api.php            # merged single-file PHP, built from api/ on build
│   └── config.php         # user-managed, never touched by build scripts
├── index.html             # Vite entry point
├── vite.config.js
├── package.json
└── README.md
```

`dist/config.php` is never generated or overwritten by any build script. It's yours to create and manage. The build writes `index.html` and merges the PHP source into a single `api.php`.

---

## Development

```bash
cp config.example.php dist/config.php
# edit dist/config.php with your DB credentials

npm install
npm run dev
```

`npm run dev` starts two processes via `concurrently`:

- **Vite dev server** at `http://localhost:5173`, serves the Vue app with full HMR
- **PHP built-in server** at `http://localhost:8000`, serves the API from `dist/`

Vite proxies all `/api.php` requests to the PHP server, so the Vue app calls `/api.php` with no hardcoded ports and behaves identically in dev and production.

### Build

```bash
npm run build
```

Runs Vite, then merges `api/db/db.php`, `api/core.php`, and `api/api.php` into a single self-contained `dist/api.php`. The result is a folder with exactly three files ready to drop onto any web server: `index.html`, `api.php`, and your `config.php`.

### Tests

```bash
./tests/run-tests.sh           # all drivers (requires Docker for MySQL/pgsql)
./tests/run-tests.sh sqlite    # SQLite only, no Docker needed
./tests/run-tests.sh mysql     # MySQL only
./tests/run-tests.sh pgsql     # PostgreSQL only
```

---

## Architecture

```
index.html   # Vue 3 SPA, table browser, filters, forms, bulk ops
    ↓ fetch POST /api.php
api.php      # HTTP entry point (POST only, JSON in/out)
    ↓
core.php     # Request handlers + validation (pure functions, no classes)
    ↓
db/db.php    # PDO abstraction (Db class + db_* shorthand functions)
    ↓
config.php   # Table/column whitelist, permissions, DB credentials
```

`api.php` is the only PHP file exposed to the web. `config.php` guards itself with a constant check, no `.htaccess` needed:

```php
if (!defined('UNIVERSAL_ADMIN_API')) die('Access denied');
```

`api.php` defines `UNIVERSAL_ADMIN_API` before requiring config. Any direct HTTP request to `config.php` is rejected immediately.

---

## Configuration

`config.php` returns a single PHP array. Everything Universal Admin does is derived from this file. Only tables and columns defined here are accessible; everything else is blocked.

```php
<?php
if (!defined('UNIVERSAL_ADMIN_API')) die('Access denied');

return [
    'database' => [
        'type' => 'mysql', // mysql | pgsql | sqlite
        'host' => 'localhost',
        'name' => 'myapp',
        'user' => 'admin',
        'pass' => 'secret',
    ],

    'tables' => [
        'users' => [
            'label' => 'Users',
            'columns' => [
                // readonly: stripped from create/update even if sent by client
                'id' => ['readonly' => true],

                // type: controls UI behavior and filter logic (not the DB column type)
                // required: overrides auto-detection (auto-detect: not nullable AND no default AND not auto_increment)
                'name' => ['type' => 'string', 'required' => true],

                // true = auto-detect type and required from DB schema
                'email' => true,

                // large_fk: reference auto-detected from DB foreign key constraints
                'organization_id' => ['type' => 'large_fk'],

                // large_fk: manually specified
                'outlet_id' => [
                    'type'      => 'large_fk',
                    'reference' => 'outlets.id',
                    'display'   => 'outlets.name',
                    'label'     => 'Outlet Name',
                ],

                // small_fk: all options loaded upfront (for small reference tables, under ~50 rows)
                'membership_id' => [
                    'type'      => 'small_fk',
                    'reference' => 'memberships.id',
                    'display'   => 'memberships.name',
                ],

                // enum: 4 ways to define options (see Type Reference below)
                'status' => [
                    'type'    => 'enum',
                    'options' => ['active', 'inactive', 'banned'],
                ],

                'age'        => ['type' => 'int'],
                'created_at' => ['type' => 'date', 'readonly' => true],
                'is_active'  => ['type' => 'bool'],
                'notes'      => ['type' => 'text'],

                // false = hidden: excluded from all responses, blocked on write
                'internal_flag' => false,
            ],
            'permissions' => [
                'create' => true,
                'read'   => true,
                'update' => true,
                'delete' => false,
            ],
            // bulk_updates: only these fields can be bulk-updated, only with these values
            'bulk_updates' => [
                'status'        => ['active', 'inactive', 'banned'],
                'membership_id' => 'small_fk', // resolves options from reference table
            ],
        ],
    ],
];
```

### Type Reference

`type` is not the DB column type. It controls filter behavior in the API and tells the frontend how to render form inputs and filters.

| Type       | Filter behavior     | Form UI hint      | Filter UI hint          |
|------------|---------------------|-------------------|-------------------------|
| `string`   | `LIKE %value%`      | Text input        | Text input              |
| `int`      | `>= min AND <= max` | Number input      | Min/max inputs          |
| `date`     | `>= from AND <= to` | Text input        | From/to inputs          |
| `text`     | `LIKE %value%`      | Textarea          | Text input              |
| `bool`     | `= 1 OR = 0`        | Toggle            | Toggle                  |
| `enum`     | `IN (values)`       | Single-select     | Multi-checkbox          |
| `small_fk` | `IN (ids)`          | Single-select     | Multi-checkbox          |
| `large_fk` | `JOIN + IN (ids)`   | Searchable select | Searchable multi-select |

**`enum` options, 4 ways:**

```php
// 1. Auto-retrieve from DB (MySQL ENUM columns only)
'status' => ['type' => 'enum']

// 2. Plain string values (label = value)
'status' => ['type' => 'enum', 'options' => ['active', 'inactive', 'banned']]

// 3. String values with custom labels
'status' => ['type' => 'enum', 'options' => ['active' => 'Active User', 'inactive' => 'Inactive User']]

// 4. Integer values with labels
'user_type' => ['type' => 'enum', 'options' => [1 => 'Admin', 2 => 'Manager', 3 => 'User']]
```

**FK distinction:** `small_fk` loads all options upfront at schema time. `large_fk` options are searched on demand via the `list` action on the reference table. Use `large_fk` for any table over ~50 rows.

---

## API

**Single endpoint:** `POST /api.php`

All requests and responses are JSON. Every response is either:

```json
{ "success": true, "data": ... }
{ "success": false, "error": "Human-readable error message" }
```

### Actions

#### `schema`

Returns full table and column definitions including resolved options for `small_fk` and `enum` columns. The frontend calls this once on load to build the entire UI dynamically.

```json
// Request
{ "action": "schema" }

// Response
{
  "success": true,
  "data": {
    "users": {
      "label": "Users",
      "columns": {
        "id":            { "type": "int",      "required": false, "readonly": true },
        "name":          { "type": "string",   "required": true,  "readonly": false },
        "outlet_id":     { "type": "large_fk", "required": false, "readonly": false,
                           "reference": "outlets.id", "display": "outlets.name", "label": "Outlet Name" },
        "membership_id": { "type": "small_fk", "required": false, "readonly": false,
                           "reference": "memberships.id", "display": "memberships.name",
                           "options": [{ "value": 1, "label": "Bronze" }, { "value": 2, "label": "Silver" }] },
        "status":        { "type": "enum", "required": false, "readonly": false,
                           "options": [{ "value": "active", "label": "active" }] }
      },
      "permissions": { "create": true, "read": true, "update": true, "delete": false },
      "bulk_updates": {
        "status": ["active", "inactive", "banned"],
        "membership_id": [{ "value": 1, "label": "Bronze" }]
      }
    }
  }
}
```

Hidden columns (`false`) are excluded entirely.

---

#### `list`

```json
// Request
{
  "action": "list",
  "table": "users",
  "page": 1,
  "per_page": 50,
  "filters": {
    "name":       "john",
    "status":     ["active", "inactive"],
    "age":        { "min": 18, "max": 65 },
    "created_at": { "from": "2024-01-01", "to": "2024-12-31" },
    "outlet_id":  [5, 12, 18],
    "is_active":  true
  },
  "sort": { "column": "created_at", "direction": "desc" }
}

// Response
{
  "success": true,
  "data": [
    { "id": 1, "name": "John Doe", "outlet_id": "Downtown Branch", "status": "active" }
  ],
  "meta": { "total": 150, "page": 1, "per_page": 50, "total_pages": 3 }
}
```

FK columns return the resolved display value, not the raw ID. `per_page` defaults to 50, max 1000. Filters on unknown or hidden columns are silently ignored.

---

#### `detail`

```json
// Request
{ "action": "detail", "table": "users", "id": 1 }

// Response
{ "success": true, "data": { "id": 1, "name": "John Doe", "outlet_id": "Downtown Branch", "status": "active" } }
```

---

#### `create`

```json
// Request
{ "action": "create", "table": "users", "data": { "name": "Jane Smith", "email": "jane@example.com", "status": "active" } }
```

Returns the full record after insert (same shape as `detail`). Readonly fields are stripped silently. Hidden columns return 400 if sent. Required fields validated on create only.

---

#### `update`

```json
// Request
{ "action": "update", "table": "users", "id": 1, "data": { "name": "John Updated", "status": "inactive" } }
```

Partial update, only fields in `data` are modified. Returns the full record after update. Readonly fields stripped silently.

---

#### `delete`

```json
// Request
{ "action": "delete", "table": "users", "id": 1 }

// Response
{ "success": true }
```

---

#### `bulk_update`

```json
// Request
{ "action": "bulk_update", "table": "users", "ids": [1, 2, 3], "field": "status", "value": "inactive" }

// Response
{ "success": true, "affected": 3 }
```

`field` must be a key in `bulk_updates` in config. `value` must be in the allowed values list. Both return 400 if invalid.

---

### Error Responses

| HTTP | When |
|------|------|
| 400  | Invalid action, invalid column, validation failed, invalid bulk_update field or value |
| 403  | Permission denied |
| 404  | Table not found, record not found |
| 500  | DB connection failed, internal error |

---

## UI (WIP)

we can write anything we want in this section, as this section is under progress

---

## Security

Everything is locked down by default. Nothing is accessible unless explicitly configured.

1. **Table whitelist**, only tables in `config.php` are reachable
2. **Column whitelist**, only visible columns (`!== false`) can be read or written
3. **Permission checks**, `create/read/update/delete` enforced per table
4. **Readonly field protection**, stripped silently on all writes
5. **Hidden field exclusion**, `false` columns never appear in responses, blocked on write (400)
6. **SQL injection prevention**, identifiers sanitized via `escapeIdentifier()` (strips non-alphanumeric), values via PDO prepared statements
7. **Type validation**, int, bool, enum, and FK values checked before write
8. **Required field validation**, enforced on `create`
9. **Bulk update whitelist**, field and value both validated against config

### Authentication `[TODO]`

Authentication is not yet implemented. The API is currently open; any request to `api.php` is processed without an auth check.

**Options under consideration:**

- **Session-based password**, single shared password in `config.php`, PHP session cookie. Simple, no user management. Good for small internal teams.
- **API key header**, static key in `config.php`, checked against `Authorization` header. Stateless, fits well with the SPA architecture.
- **HTTP Basic Auth via web server**, handled entirely at the Nginx/Apache layer, zero PHP changes. Good if you already manage server-level auth.
- **Reverse proxy auth**, put the whole admin behind a VPN or authenticated proxy (e.g., Cloudflare Access). Zero application-level changes.

Until auth is implemented, do not expose `dist/` to the public internet.

---

## Comparison to Adminer

Adminer is the direct inspiration for this project. It proved that powerful database tooling doesn't need to be bloated. Universal Admin takes that philosophy toward a different audience.

| Feature      | Adminer             | Universal Admin                         |
|--------------|---------------------|-----------------------------------------|
| Target user  | Developers, DBAs    | End users + developers                  |
| SQL access   | Full raw SQL        | None, config-driven only                |
| UI           | Server-rendered     | Vue 3 SPA                               |
| Setup        | Drop 1 file         | Drop 3 files + config                   |
| Foreign keys | Manual JOIN queries | Auto-joined, small/large FK distinction |
| Filters      | All SQL operators   | Type-specific, frontend-friendly        |
| Bulk actions | Limited             | Configurable whitelist                  |
| DB layer     | Adminer internals   | Own PDO abstraction (`db/db.php`)       |

---

## Roadmap

Known gaps, not promises. Contributions welcome.

- Authentication (see [Authentication](#authentication-todo) above)
- CSRF protection for mutations
- HTTPS enforcement
- Rate limiting
- IP allowlist
- Audit logging
- Custom validation rules in config
- Computed / virtual columns
- Multi-table views
- Webhooks on CRUD events

---

## Credits

Inspired by [Adminer](https://www.adminer.org/) by Jakub Vrána, the gold standard for single-file database tooling. Huge thanks to Jakub and all Adminer contributors for 15+ years of excellent open source work.
