# Universal Admin

A web-based database tool for SQLite, MySQL, PostgreSQL and SQL Server, in one file. Point it at a database and you get lists, search, filters, forms, links between tables shown as names, a SQL page, a diagram and structure changes, in a calm web UI that works on a phone. Use it on your own machine, or hand it to your team with their own logins. Nothing to install: no PHP, no web server, no Node, and no database of its own: it keeps nothing but what you put in your config file.

```
universal-admin --db postgres://ana:secret@localhost/shop
```

`ana` is your database account, `secret` its password, `localhost` the server and `shop` the database: put in your own. Open the address it prints, and every table is there. Website: [UniversalAdmin.dev](https://universaladmin.dev), where you can also [try it on a SQLite file](https://universaladmin.dev/try/) without installing anything.

[![Universal Admin in two and a half minutes: watch the walkthrough](https://universaladmin.dev/video/walkthrough.jpg)](https://universaladmin.dev/#walkthrough)

## Why it exists

Inspired by Adminer, made for people. Adminer is brilliant: one file, any database, nothing to set up. Universal Admin keeps that spirit and adds what the database alone can't tell you:

| The database says | People mean |
|---|---|
| `outlet_id = 3` | "Downtown" |
| Forty columns | The five that matter |
| `orders.customer_id = 7` | "Ana's orders, on Ana's page" |

It reads your database's structure and makes those human choices for you: links show names and become searchable dropdowns, a customer's page lists their orders, `created_at` fills itself in, and `password_digest` stays hidden. When a guess is wrong, one line in a config file fixes it. Good enough for you, clear enough to hand to your team.

It is not a dashboard, a reporting tool, or a place for business logic.

## What you get

| Part | What it does |
|---|---|
| Lists | Paging, search across text and linked names, sorting, and filters: text, from–to ranges, yes/no, and "any of these" with a "None" choice, each choice showing how many rows it has. The whole list state lives in the URL, so a filtered list can be bookmarked or shared, or downloaded as Excel or CSV: every matching row, with each link's name beside its id. The Columns menu picks which columns a list shows, remembered in your browser. On a screen with a mouse, double-click a cell to change it in place: Enter saves, Esc puts it back. |
| Links between tables | Foreign keys become dropdowns that show a name, not an id. Each record shows tabs of the rows in other tables that point to it, with how many each has and an Add button that fills the link in; a line under the title names the non-empty ones. Delete says what points to the row before asking. A polymorphic pair (Rails' `commentable_type` and `commentable_id`, Laravel's morphs) reads "Review #10" and opens that row. |
| Forms | One input per column type, as wide as its values need, with the error beside the field. Read-only values are plain text, an empty date reads "Not set" until clicked, pictures show as pictures, file columns (BLOB, bytea) download and take an upload of up to 16 MB, emails and phone numbers have a copy button, JSON is checked as you type. The key, timestamps and counters sit in a collapsed System section. Duplicate opens a new form filled in from a row, without its key and timestamps. A column's comment in the database shows as help under its field. When the database refuses a change, you get a plain explanation ("Other rows still point to this one"). |
| Many rows at once | Select rows, then set a status, a link or a yes/no on all of them, or delete them. A refused bulk delete deletes nothing. Where the config allows, a CSV file adds many rows (checked first, all or none), and a table can be emptied after typing its name. |
| Views | Lists that join tables, such as orders with their customer's email and their outlet's city, or grouped lists with totals, such as sales by city; defined in the config. |
| Dates | One format everywhere, "20 Nov 2026, 18:30" in your own time, "3 hours ago" when recent, the exact UTC time on hover. A datetime column without a time zone is taken as UTC, as Rails, Laravel and Django store them. |
| Start page | Where you are (engine, database, login, query page), a search across every table, your pinned and recent tables, and every table with its row count: exact on small tables, the database's own estimate on big ones, so it stays quick on millions of rows. |
| Sidebar | Pin tables from their page; recently opened ones show too. Linking tables (two links and nothing else) wait behind a toggle. Kept in your browser. |
| Appearance | Each person picks, kept in their browser: theme (device, light, dark, midnight), text size, compact or comfortable rows, centred or full-width reading pages, a plain or navy sidebar, cards Outlined, Raised or Flat (or border, shadow, rounded corners and fill one by one), and striped rows. |
| Setup page | How the admin is set up, in words: the database (engine and version, server, the account it reads with) and a checklist of what the admin does, each thing on or off, with the setting that turns an off one on; then each table's size, indexes and notes, which settings came from your config, which were guessed, which tables and columns are hidden, the SQL behind each view, and the whole setup as YAML to copy. It also lists the database's procedures, functions and triggers, with their definitions, to read. |
| SQL download | A table (from its list's menu) or the whole database (from the Setup page) as SQL that makes it again: the structure in the database's own words, then every row, links checked only once everything is in. It loads into an empty database of the same kind. It reads every column the account may, hidden ones too, so it's there only where the query page is. Where the database's own tool is installed on the machine Universal Admin runs on (pg_dump at least as new as the server, mysqldump or mariadb-dump), the Setup page also offers a full backup made by it; for SQLite, a copy of the file. The account's password reaches the tool through its environment, never its command line. With `query: write`, Load a .sql file on the Setup page runs such a file back in as a whole, after asking. |
| Structure | Each table's Structure page (its list's menu) shows its columns, types and indexes. With `query: write`, it also adds, renames and deletes columns and indexes, renames or deletes the table, and the Setup page makes new tables (a key that counts up, and timestamps if you like). Every change is written in the database's own SQL, shown before it runs, and run like the query page runs a change, so the account's own rights decide. Every page shows the new structure at once, also after a CREATE, ALTER or DROP typed on the query page. It also changes a column's type (not on SQLite, which can't in place; MySQL keeps the column's default, AUTO_INCREMENT and comment), and lists the table's triggers. |
| Login | Adminer's way: people log in with their own database account, and pick a database when the config names none. The database checks the password, and the account's rights decide what each person sees and may change. Superuser accounts are refused unless the config allows them. |
| People | For accounts that may create accounts: who can do what, in words ("Can view Customers and Outlets", "Can edit only Email in Customers"), read from the database's own rights. New accounts, passwords, and view, add, edit or delete per table or per column, each confirmed in words first and logged; never your own account or a superuser. Rights from a group or row rules are named as set elsewhere and left alone. |
| Diagram | Every table you can see as a box of its columns, with a line for each link to the row it points to; tables others point to stand on the left. Point at a table to light up its links; its name opens it. Big databases start with only keys and links, and over 30 tables, focused on one table and the tables it links with; clicking a table moves there. The Tables picker shows all tables or the ones you tick, alone or one or two steps out, and each table's menu has See on the diagram. Zoom with the buttons or Ctrl and the wheel. |
| Query | A SQL scratchpad in tabs, each with its own script and result (rename with a double-click; close, clear or close all, with Undo): Ctrl/Cmd+Enter runs the selection or the statement the cursor is in, the scripts stay in your browser, table and column names are suggested as you type (or with Ctrl+Space), results show as a table or download as Excel or CSV. Explain shows how the database would run a statement without running it, and a .sql file can be opened into the script. Read-only unless the config says `query: write`, and then it asks before changing data. With `processes: true`, it also lists the database's running queries, with Stop. Generate SQL adds a ready SELECT, INSERT, UPDATE or DELETE for the table you pick, in the database's own SQL, to finish and run; each table's menu has Query this table. The history keeps the last 100 runs in your browser, each with when, how long and what came back, and can be searched. |

## Quick start

On Linux or macOS, this downloads the latest release for your machine into the current folder, checked against the release's checksums:

```
curl -fsSL https://universaladmin.dev/install.sh | sh
./universal-admin --db sqlite:./app.db
```

Or download it yourself from the [latest release](https://github.com/technoprodev/universal-admin/releases/latest) and unpack it:

| System | Download |
|---|---|
| Linux | [Intel/AMD](https://github.com/technoprodev/universal-admin/releases/latest/download/universal-admin_linux_amd64.tar.gz), [ARM](https://github.com/technoprodev/universal-admin/releases/latest/download/universal-admin_linux_arm64.tar.gz) |
| macOS | [Apple silicon](https://github.com/technoprodev/universal-admin/releases/latest/download/universal-admin_darwin_arm64.tar.gz), [Intel](https://github.com/technoprodev/universal-admin/releases/latest/download/universal-admin_darwin_amd64.tar.gz) |
| Windows | [Intel/AMD](https://github.com/technoprodev/universal-admin/releases/latest/download/universal-admin_windows_amd64.zip), [ARM](https://github.com/technoprodev/universal-admin/releases/latest/download/universal-admin_windows_arm64.zip) |

The programs aren't signed by Apple or Microsoft yet. On macOS, a program downloaded in the browser is stopped the first time; `xattr -d com.apple.quarantine universal-admin` lets it run (the script above doesn't need this). On Windows, SmartScreen may ask once: choose More info, then Run anyway.

With Docker, give it a database URL without the password, so people log in, and a key for their logins (32 characters or more):

```
docker run -p 8080:8080 -e UA_SESSION_SECRET=change-me-to-32-or-more-characters ghcr.io/technoprodev/universal-admin --db postgres://db.example.com/shop
```

Inside the container, `localhost` is the container itself: a database on your own machine is `host.docker.internal` (on Linux, also add `--add-host=host.docker.internal:host-gateway`). To use a config file, mount its folder at `/data`.

To build it from source instead (Go 1.27 or newer, Node 20 or newer):

```
git clone https://github.com/technoprodev/universal-admin
cd universal-admin
go generate ./web            # builds the web app, which goes inside the binary
go build ./cmd/universal-admin
```

To shape it, write a config file from your database and edit it:

```
./universal-admin init --db postgres://ana:secret@localhost/shop
./universal-admin            # reads ./config.yaml
```

## Connecting

| Database | URL |
|---|---|
| SQLite | `sqlite:./app.db` |
| MySQL, MariaDB | `mysql://ana:secret@localhost:3306/shop` |
| PostgreSQL | `postgres://ana:secret@localhost:5432/shop?sslmode=disable` |
| SQL Server | `sqlserver://ana:secret@localhost:1433/shop`, or with a named instance `sqlserver://ana:secret@localhost/SQLEXPRESS/shop` |

Whatever the URL leaves out, the login page asks for:

| `connect:` | People see | Open to the network? |
|---|---|---|
| `postgres://ana:secret@db/shop` | Straight into shop, no login | No |
| `postgres://ana@db/shop` | A password box | Yes |
| `postgres://db/shop` | Username and password | Yes |
| `postgres://db` | Username and password, then a list of databases to pick from | Yes |
| `postgres://` | The server's address too, as in Adminer | No |
| Nothing (no `--db` and no config file) | The server's type and address too, as in Adminer; for a SQLite file, just its path | No |
| `sqlite:./app.db` | Straight in (SQLite has no accounts) | No |

To let people pick from several servers, of any types, list them instead of `connect`:

```yaml
servers:
  Main: postgres://db1.internal
  Legacy: mysql://10.0.0.5:3306
```

The login page then shows a Server list with only these, then the account, then the databases it may open. Each address names a server and nothing more: no account (people log in with their own) and no database (they pick one). Since nothing else can be reached, this is open to the network. `--db` picks one server and skips the list.

People who log in use their own database accounts: the database checks the password, and each account's rights decide what that person sees and may change, so give staff accounts with only the rights they need. When nobody logs in, or people type the server (which would let anyone point the admin at machines inside your network), the admin is for your own machine only: it refuses to listen where other machines can reach it, and refuses requests that come through a proxy or tunnel, or that a web page sends under another site name.

On SQL Server, an account is a login with a user of the same name in the database; the People page makes both, and the server's password policy applies. A superuser is a member of sysadmin. The tables are those of the account's default schema, usually `dbo`. SQL Server has no read-only transactions, so the query page asks the server first whether a statement returns rows: one that does runs in a transaction that is always rolled back, and one that doesn't is a change. Stop on a running query ends its session, the only way SQL Server stops another session's query.

With several databases, each one's pages live under its own path (`/shop/t/customers`), so links name the database and two tabs can show two databases.

### Dev mode

For a developer on their own machine, `--dev` (or `dev: true` in the config) turns everything on at once: tables and columns the guesses hide (`schema_migrations`, `password_digest`) are shown, marked "hidden by default"; write queries, running queries, the Structure page, CSV import and emptying work on every table; superuser accounts may log in. Like no-login mode, it answers only this machine. Whatever your config hides stays hidden.

```sh
./universal-admin --dev --db postgres://me:secret@localhost/app_development
```

In a config file, `${NAME}` is replaced with an environment variable, so a password can stay out of the file: `connect: postgres://admin:${DB_PASSWORD}@db/shop`.

Everything is optional except `connect`. Whatever is left out is read from the database at start, so a config only needs what you want different. Settings for a database go under its name in `databases`, even when there is only one (for SQLite, the name is the file's, without `.db`). `universal-admin init` writes a config with a line per column, so you edit instead of typing from nothing:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/technoprodev/universal-admin/main/internal/config/schema.json
label: Kopi Shop
connect: postgres://localhost/shop
databases:
  shop:
    tables:
      customers:
        label: Customers
        list_columns: [id, email, outlet_id, status, created_at]
        columns:
          id: {label: ID} # int, read-only
          email: {label: Email} # string, required
          outlet_id: {label: Outlet} # int, link to outlets, shows name
          status: {label: Status, type: enum, options: [active, {value: banned, label: Banned}]}
          password_digest: {hidden: true} # string, looks like a secret, hidden by guess
          created_at: {label: Created at} # datetime, filled in on create
```

With no database in `--db` (`postgres://ana:secret@localhost`), `init` writes a block for every database the account can open, or for the ones `--only shop,crm` names.

`universal-admin check` checks a config without starting the admin: the settings first (a typo is reported with its line and the setting it was probably meant to be), then every table and column it names against the database. When people log in, the file has no account to read the database with; give one for the check: `--db postgres://ana:secret@localhost/shop`.

The first line lets editors such as VS Code check the file and complete settings as you type; AI tools given the same schema write valid configs too. `universal-admin schema` prints it.

### The app

| Setting | Meaning |
|---|---|
| `connect` | Where the database is; see [Connecting](#connecting). Required, unless `servers` is given. |
| `servers` | The servers people pick from at login, by name, instead of `connect`; see [Connecting](#connecting). |
| `label` | The app's name in the sidebar and the browser tab. |
| `base_path` | The path it is reached at behind a proxy that strips it, such as `/admin/`. Defaults to `/`. |
| `listen` | Address to serve on. Defaults to `:8080` when people log in, and `127.0.0.1:8080` when the admin is for this machine only. |
| `allow_superuser` | `true` lets superuser accounts (`postgres`, `root`, `sa`) log in. Off by default. |
| `query` | The query page: `read` (default), `write` (may change data, after a confirmation, where the account is allowed to) or `off`. |
| `query_timeout` | How long a query may run, such as `30s` (default) or `2m`. |
| `processes` | `true` shows the database's running queries on the query page, with Stop. The database decides what each account sees and may stop: its own queries, or everyone's with the right grants. Not on SQLite. |
| `only_listed` | `true` shows only the databases named under `databases` in the database picker. |
| `databases` | Settings per database, by its name. A database not named here opens with no settings. |

### Per database

| Setting | Meaning |
|---|---|
| `label` | Its name in the database picker. |
| `only_listed` | `true` shows only the tables named under `tables`. |
| `tables` | Settings per table, by its name in the database. The sidebar follows this order, then the remaining tables. |
| `views` | Lists across tables, by a name you choose. |

### Per table

| Setting | Meaning |
|---|---|
| `label` | Its name in the sidebar. |
| `hidden` | `true` leaves the table out entirely: no page, no API, no links to it. |
| `columns` | Settings per column. |
| `list_columns` | The columns a list shows at first, in order (without it, up to 8 picked by meaning). Each person can change them in the list's Columns menu; their pick stays in their browser. |
| `sort` | The list's default order, such as `created_at desc`. |
| `permissions` | `{create, read, update, delete}`, each `true` or `false`. A table without a single-column primary key uses a unique column that can't be empty (a code, an email) to tell rows apart; with neither, its rows can be viewed and added to, not changed. |
| `bulk_edit` | Columns that can be set on many rows at once (choices, links, yes/no). Without it, every such column people may change; `[]` turns it off. |
| `import` | `true` lets people add rows from a CSV file: read in the browser, matched to columns by name or label, every row checked before any is saved, then all saved or none. A list downloaded as CSV imports back. |
| `empty` | `true` lets people delete every row at once, after typing the table's name. Rows other tables still point to stop it, and then nothing is deleted. |
| `related` | The tabs on a record: `[{table: orders, via: customer_id, label: Purchases}]`. `[]` turns them off. |

### Per column

| Setting | Meaning |
|---|---|
| `label` | Its name in lists and forms. |
| `hidden` | `true` never reads or writes it. |
| `readonly`, `required` | Override what the database says. |
| `type` | `string`, `text`, `int`, `decimal`, `bool`, `date`, `datetime`, `time`, `enum`, `json`, `binary` or `relation`, when the database's own type isn't the right one (an int that holds a status). |
| `options` | The choices of an `enum`: bare values, or `{value, label}`. MySQL and PostgreSQL enums bring their own. |
| `relation` | `{table, key, display}`: link the column to another table when the database has no foreign key. `key` defaults to that table's primary key, `display` to its name-like column. |
| `widget` | The form input: `text`, `textarea`, `number`, `toggle`, `date`, `datetime`, `time`, `select`, `relation`, `json` or `none`. |
| `filter` | How the list filters it: `contains`, `range`, `in`, `equals` or `none`. |
| `auto` | `created` (filled on insert), `updated` (on every save) or `none`. |

### Views

```yaml
views:
  sales_by_city:
    label: Sales by city
    table: orders
    columns: [id, total, customers.email, outlets.city]
```

Each row is one row of `table`. A column is either one of its own or `table.column` from any table reachable through links. The path is found by itself, and the column is named after the link that reached it ("Outlet city").

A view with `group_by` has one row per value of that column instead, with totals for each group; clicking a group opens the table's list filtered to it:

```yaml
views:
  sales_by_city:
    table: orders
    group_by: outlets.city
    columns: [count, sum(total), avg(total)]
```

The totals are `count`, `sum(column)`, `avg(column)`, `min(column)` and `max(column)`, where a column can again come through links.

## Letting your AI read it

`universal-admin mcp` lets an AI tool (Claude Code, Claude Desktop, Cursor, anything that speaks MCP) read the database through the admin. It sees what a person would see: the tables and columns the config shows, links with their names, secrets hidden. It is read-only: it can list tables, describe one, list and search rows, get a row, and run a SELECT; a statement that would change data is refused. It reads as the account in the address, whose own rights still apply, so give it an account made for it, with only the rights the AI should have (the People page makes one). Superuser accounts are refused unless the config allows them.

```
claude mcp add shop -- /path/to/universal-admin mcp --db postgres://ai_reader:pw@localhost/shop
```

With a config file, add `--config config.yaml`: its labels, hidden tables and columns, and `query: off` (no SQL at all) apply. Hidden columns are hidden from lists, not from SQL: to keep the AI from reading a column, take the account's right to it away.


### Claude Code plugin

To have Claude Code set Universal Admin up for you (install it, run it against your database, write its config, connect it over MCP), add its plugin:

```
/plugin install universal-admin --marketplace technoprodev/universal-admin
```

On an older Claude Code, the same in two steps: `/plugin marketplace add technoprodev/universal-admin`, then `/plugin install universal-admin@universal-admin`.

## Running it on a server

It's one program: copy the binary and the config, and start it as a service.

```ini
# /etc/systemd/system/universal-admin.service
[Service]
ExecStart=/opt/universal-admin/universal-admin --config /opt/universal-admin/config.yaml
WorkingDirectory=/opt/universal-admin
Environment=DB_PASSWORD=...
Restart=always
```

For HTTPS, put it behind any reverse proxy (Caddy, nginx, Cloudflare Tunnel). To serve it under a sub-path such as `/admin/`, have the proxy strip that prefix and set `base_path: /admin/`, so links and assets point the right way. Logins survive restarts: the login cookie holds the account, encrypted with a random key the program writes on first start to `.universal-admin-secret` next to the config, readable by its owner only. In a container whose disk is thrown away, set `UA_SESSION_SECRET` (32 characters or more) instead.

## Development

| Part | Where |
|---|---|
| Config file: types, YAML, JSON Schema | `internal/config` |
| Reading a database's structure | `internal/db` |
| Config plus structure, guesses, the Setup page | `internal/model` |
| Queries and checks for every read and write | `internal/store` |
| HTTP API, login | `internal/api` (routes listed at the top of `api.go`) |
| The API contract | `internal/api/contract.json` |
| The web app (Vue 3, Alloy CSS) | `web/` |
| The program built for the browser, and the page around it (universaladmin.dev/try) | `cmd/try`, `try/`, `scripts/try-build.sh` |

`npm run dev` in `web/` serves the app with hot reload and sends `/api` to a Go server you start beside it (`go run ./cmd/universal-admin --db sqlite:./app.db`).

Tests come in three layers, held together by the API contract, which describes every request and response. When the API changes, change the contract first.

| Command | Tests |
|---|---|
| `scripts/test.sh` | All three layers. Starts MySQL, PostgreSQL and SQL Server in Docker. |
| `scripts/test.sh sqlite` | Go only, on SQLite, without Docker. |
| `scripts/test.sh web` | The web app on its own, on fake answers checked against the contract. |
| `scripts/test.sh e2e` | The real app in a browser, desktop and phone: every table, record, link and tab, plus the everyday tasks. |

Every type each database has goes through a round trip on all three engines: written, read back, found by its filter, changed and cleared.

### The tour

`tour/postgres.sql` is a small agency (teams, people, projects, tasks) made to use everything: every Postgres type with an ordinary, an empty and an edge-case row, every rule worked out from names, every kind of link, a table without a key, framework tables, a row rule, a group account and three demo accounts. `scripts/tour.sh` loads it afresh and opens it at one of five levels of setup, on the test PostgreSQL:

| Command | Setup |
|---|---|
| `scripts/tour.sh 1` | Only a URL with an account in it: straight in, no config. |
| `scripts/tour.sh 2` | A URL without the account: the login page (`tour_owner` / `tour-owner`, `tour_ana` / `tour-ana`, `tour_budi` / `tour-budi`). |
| `scripts/tour.sh 3` | A URL without a database: log in, then pick. |
| `scripts/tour.sh 4` | `tour/4-touched.yaml`: a few settings by hand. |
| `scripts/tour.sh 5` | `tour/5-everything.yaml`: every setting once. |

The tests load the tour too and check every level, so it stays in step with the code.

The landing page's screenshots (`site/images`) are taken from the tour: with `scripts/tour.sh 5` running, `cd web && node scripts/site-shots.mjs` takes them again.

## License

MIT. See LICENSE. Built with Go, Vue and Alloy CSS.

## Read more

- [Alloy CSS](https://alloyhtml.com/docs), the stylesheet the web app is built with
- [JSON Schema of the config](internal/config/schema.json)
- [API contract](internal/api/contract.json)
