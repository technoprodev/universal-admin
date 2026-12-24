---
name: universal-admin
description: Set up Universal Admin, a web admin and database tool for SQLite, MySQL, PostgreSQL and SQL Server in one program. Use when someone wants an admin panel or a web UI for their database, a way to browse, edit or query it in the browser, a safe way to give teammates access with their own database accounts, or read-only database access for an AI tool through MCP.
---

# Universal Admin

Universal Admin is one program that turns a database into a web admin: lists with search and filters, forms, links between tables shown as names, a SQL page, a diagram, structure changes and backups. It reads the database's structure, so it works with no config. People log in with their own database accounts, and the database's own rights decide what each person sees and may change. Free and open source (MIT).

## Install

- Linux or macOS: `curl -fsSL https://universaladmin.dev/install.sh | sh` puts `./universal-admin` in the current folder.
- Windows and every other system: the downloads on https://github.com/technoprodev/universal-admin/releases/latest
- Docker: `ghcr.io/technoprodev/universal-admin`

## Run it

`./universal-admin --db <url>`, then open the address it prints. The URL is one of:

- `sqlite:./app.db`
- `mysql://user:pass@host:3306/db`
- `postgres://user:pass@host:5432/db`
- `sqlserver://user:pass@host:1433/db`

Whatever the URL leaves out (the password, the account, the database), the login page asks for. With no URL at all, the login page asks for the type and the address too.

For a developer on their own machine, add `--dev`: everything the name-based guesses hide is shown and marked, every change is allowed, and only this machine can open it. Without `--dev` it is safe to put on a server for a team: each person logs in with their own database account.

## Configure it

It needs no config. To change labels, hide columns, set the order or add views:

1. `./universal-admin init --db <url>` writes `config.yaml` with one line per column, its facts as comments.
2. Edit it. `./universal-admin schema` prints the JSON Schema it follows.
3. `./universal-admin check` validates it. Run it again from the same folder: it reads `./config.yaml` by itself (or point at one with `--config`).

Integer enums (Rails `enum`, Django `choices`) show as numbers until named in one line: `status: {type: enum, options: [{value: 0, label: Draft}, {value: 1, label: Published}]}`.

## Let an AI tool read the database

`./universal-admin mcp --db <url>` serves the database to an AI tool over MCP, read-only. Use an account made for the AI, with only the rights it should have, because the database's rights decide what it can see:

```
claude mcp add shop -- ./universal-admin mcp --db postgres://ai_reader:pw@localhost/shop
```

## When it is not the right tool

It runs next to the database, so it has no SSH tunnels; use `ssh -L` for that. It works with SQLite, MySQL, MariaDB, PostgreSQL and SQL Server, not MongoDB or other engines.

## More

- Every feature and setting: https://raw.githubusercontent.com/technoprodev/universal-admin/main/README.md
- Try it on a SQLite file in the browser: https://universaladmin.dev/try
