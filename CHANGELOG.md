# Changelog

Each release's notes. The release workflow publishes a version's section as its notes on GitHub, so each version gets a `## <version>` heading.

## 1.0.0

The first release. Inspired by Adminer, made for people: point it at SQLite, MySQL or PostgreSQL and get an admin panel your team can read, in one program with nothing else to install.

- Downloads for Linux, macOS and Windows (Intel and ARM), and a Docker image at `ghcr.io/technoprodev/universal-admin`.
- Lists with search, sorting and filters that show how many rows each choice has; the whole list lives in the address, and downloads as CSV.
- Links between tables show names, not ids; each record has tabs of the rows that point to it, with their counts.
- Forms with one input per column type, plain explanations when the database refuses a change, and Duplicate.
- Changes to many rows at once, CSV import (all or nothing) and emptying a table, where the config allows.
- Views that join tables, and grouped views with totals.
- Logins with the database's own accounts, so its rights decide who sees and changes what; a People page that says who can do what, in words.
- A query page with tabs, read-only unless the config allows changes.
- Works with no config at all; `init` writes one from your database, one line per column, and `check` checks it.

Every setting is in the README.
