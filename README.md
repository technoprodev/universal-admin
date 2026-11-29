# Universal Admin

An admin panel for your database in one file. Point it at SQLite, MySQL or PostgreSQL and you get lists, search, filters, forms, links between tables and changes to many rows at once, in a calm web UI that works on a phone. Nothing to install: no PHP, no web server, no Node, no second database.

```
universal-admin --db postgres://user:pass@localhost/shop
```

Open the address it prints, and every table is there. Website: https://technoprodev.github.io/universal-admin/

## Why it exists

Database tools like Adminer and phpMyAdmin show tables the way the database sees them: ids instead of names, every column at once, one table at a time. That's right for a developer and wrong for the people who run the business. Building a custom admin panel fixes that but takes days, and the result is the same repetitive code every time.

Universal Admin sits in between. It reads your database's structure and makes the human choices for you: an `outlet_id` shows "Downtown" and becomes a searchable dropdown, a customer's page lists their orders, `created_at` fills itself in, and `password_digest` stays hidden. When a guess is wrong, one line in a config file fixes it.

It is not a dashboard, a reporting tool, or a place for business logic.

## What you get

| Part | What it does |
|---|---|
| Lists | Paging, search across text and linked names, sorting, and filters: text, from–to ranges, yes/no, and "any of these" with a "None" choice. The whole list state lives in the URL, so a filtered list can be bookmarked or shared. |
| Links between tables | Foreign keys become dropdowns that show a name, not an id. Each record shows tabs of the rows in other tables that point to it, and each tab has an Add button that fills the link in. |
| Forms | One input per column type, with the error beside the field. When the database refuses a change, you get a plain explanation ("Other rows still point to this one"). |
| Many rows at once | Select rows, then change a status or a link on all of them, or delete them. A refused bulk delete deletes nothing. |
| Views | Lists that join tables, such as orders with their customer's email and their outlet's city, defined in the config. |
| Setup page | How the admin is set up, in words: which settings came from your config, which were guessed, which tables and columns are hidden, and the whole setup as YAML to copy. |
| Login | Adminer's way: people log in with their own database account. The database checks the password, and the account's rights decide what each person sees and may change. Superuser accounts are refused unless the config allows them. |
| Query | A SQL scratchpad: Ctrl/Cmd+Enter runs the selection or the statement the cursor is in, the script stays in your browser, results show as a table or download as CSV. Read-only unless the config says `query: write`, and then it asks before changing data. |

## Quick start

There is no release download yet. Build it from source (Go 1.22 or newer, Node 20 or newer):

```
git clone https://github.com/technoprodev/universal-admin
cd universal-admin
go generate ./web            # builds the web app, which goes inside the binary
go build ./cmd/universal-admin
./universal-admin --db sqlite:./app.db
```

To shape it, write a config file from your database and edit it:

```
./universal-admin init --db postgres://user:pass@localhost/shop
./universal-admin            # reads ./config.yaml
```

## Database URLs

| Database | URL |
|---|---|
| SQLite | `sqlite:./app.db` |
| MySQL, MariaDB | `mysql://user:pass@host:3306/name` |
| PostgreSQL | `postgres://user:pass@host:5432/name?sslmode=disable` |

Leave the account out (`postgres://localhost/shop`) and people log in with their own database accounts, as in Adminer; give staff accounts with only the rights they need. Put one in (`postgres://ana:pw@localhost/shop`) and the admin runs as that account, for your own machine only. SQLite has no accounts, so it's always for your own machine. Without a login it also refuses requests that come through a proxy or tunnel, or that a web page sends under another site name, so nothing can bring the internet in by the back door.

In a config file, `${NAME}` is replaced with an environment variable, so a password can stay out of the file: `database: postgres://admin:${DB_PASSWORD}@db/shop`.

## What it guesses

Every guess is only a default: any setting in the config wins, and the Setup page shows which settings were guessed. The guesses were measured on a real 176-table Rails app.

| It sees | It does | To undo |
|---|---|---|
| A foreign key | A dropdown showing the linked row's name (its `name`, `title`, `email` or first text column), and a tab on the linked record | `type: int` on the column |
| `user_id` with no foreign key, and a `users` table | The same link, guessed from the name (`parent_id` links to its own table) | `type: int` |
| `notable_id` next to `notable_type` | Nothing: it points at different tables, so it stays a number | |
| `created_at`, `updated_at` (also `inserted_at`, `modified_at`) | Filled in by the server on save, read-only in forms | `auto: none` |
| `*_count` | Read-only: the app keeps that count | `readonly: false` |
| `password_digest`, `*_token`, `*_secret`, `api_key` | Hidden | `hidden: false` |
| `schema_migrations`, `ar_internal_metadata`, Laravel's `migrations`, Django's `django_*`... | The table is hidden | `hidden: false` on the table |
| A table with more than 8 columns | Its list shows the 8 most useful (key, name, email, status, links, created_at); the record page shows all | `list_columns` |
| `created_at`, `dob`, `api_key` as labels | "Created at", "Date of birth", "API key" | `label` |

Some things are better set by hand, because the database doesn't hold them. The names of a status column's states are the main one: they live in your app's code, so `init` leaves a hint beside status-like columns.

## Configuration

Everything is optional except `database`. Whatever is left out is read from the database at start, so a config only needs what you want different. `universal-admin init` writes one with a line per column, so you edit instead of typing from nothing:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/technoprodev/universal-admin/main/internal/config/schema.json
database: postgres://admin:${DB_PASSWORD}@localhost/shop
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

The first line lets editors such as VS Code check the file and complete settings as you type; AI tools given the same schema write valid configs too. `universal-admin schema` prints it.

### Top level

| Setting | Meaning |
|---|---|
| `database` | The database URL. Required. |
| `app_name` | The name in the sidebar and the browser tab. |
| `base_path` | The path it is reached at behind a proxy that strips it, such as `/admin/`. Defaults to `/`. |
| `listen` | Address to serve on. Defaults to `:8080` when people log in, and `127.0.0.1:8080` when nobody does. An address other machines can reach needs logins. |
| `allow_superuser` | `true` lets superuser accounts (`postgres`, `root`) log in. Off by default. |
| `query` | The query page: `read` (default), `write` (may change data, after a confirmation, where the account is allowed to) or `off`. |
| `query_timeout` | How long a query may run, such as `30s` (default) or `2m`. |
| `only_listed` | `true` shows only the tables named under `tables`. |
| `tables` | Settings per table, by its name in the database. The sidebar follows this order, then the remaining tables. |
| `views` | Lists across tables, by a name you choose. |

### Per table

| Setting | Meaning |
|---|---|
| `label` | Its name in the sidebar. |
| `hidden` | `true` leaves the table out entirely: no page, no API, no links to it. |
| `columns` | Settings per column. |
| `list_columns` | The columns a list shows, in order. |
| `sort` | The list's default order, such as `created_at desc`. |
| `permissions` | `{create, read, update, delete}`, each `true` or `false`. Tables without a single-column primary key can be viewed and added to, not changed. |
| `bulk_edit` | Columns that can be set on many rows at once (choices, links, yes/no). |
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
    base: orders
    columns: [id, total, customers.email, outlets.city]
```

Each row is one row of `base`. A column is either a base column or `table.column` from any table reachable through links. The path is found by itself, and the column is named after the link that reached it ("Outlet city").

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

`npm run dev` in `web/` serves the app with hot reload and sends `/api` to a Go server you start beside it (`go run ./cmd/universal-admin --db sqlite:./app.db`).

Tests come in three layers, held together by the API contract, which describes every request and response. When the API changes, change the contract first.

| Command | Tests |
|---|---|
| `scripts/test.sh` | All three layers. Starts MySQL and PostgreSQL in Docker. |
| `scripts/test.sh sqlite` | Go only, on SQLite, without Docker. |
| `scripts/test.sh web` | The web app on its own, on fake answers checked against the contract. |
| `scripts/test.sh e2e` | The real app in a browser, desktop and phone: every table, record, link and tab, plus the everyday tasks. |

## License

MIT. See LICENSE.

## Read more

- [Alloy CSS](https://alloyhtml.com/docs), the stylesheet the web app is built with
- [JSON Schema of the config](internal/config/schema.json)
- [API contract](internal/api/contract.json)
