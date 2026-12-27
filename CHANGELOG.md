# Changelog

Each release's notes. The release workflow publishes a version's section as its notes on GitHub, so each version gets a `## <version>` heading.

## Unreleased

- Built on Alloy CSS 1.6.0: fields the browser fills in for you (a saved login) keep the app's own colours.
- A Claude Code plugin from the repo itself: `/plugin install universal-admin --marketplace technoprodev/universal-admin` teaches Claude to install Universal Admin, run it against a database, write its config and connect it over MCP.

## 1.8.4

- Running a query again keeps the last result on screen until the new one arrives; Running shows only when it takes longer than 0.3 s, so a fast query no longer makes the table and Download blink.
- The query page's status line keeps its place and size from Running to the result, so the result doesn't jump 8px when it arrives.

## 1.8.3

- A long query shows how long it has run, and Run turns into Stop, which ends the query in the database too (on MySQL with KILL QUERY; the other drivers cancel by themselves). Downloads say they are being prepared, counting the seconds, until the file is saved, and go one at a time: pressing again no longer gives the same file three times.
- The sidebar's foot card is tighter: a smaller circle, the version right under the name, and in dev mode a DEV tag after the version.

## 1.8.2

- While a message showed at the bottom (Done., Copied, a closed tab with Undo), a tap anywhere on a phone did nothing for up to 8 seconds: adding or closing a query tab took several tries. Taps work at once again.

## 1.8.1

- MySQL refuses a value that doesn't fit, as PostgreSQL and SQL Server do: on a server without strict mode, changing a column holding 100000 to SMALLINT used to clip it to 32767 without a word; now the change is refused and nothing changes. Every MySQL connection adds strict mode to the server's own modes (an address that sets `sql_mode` keeps its own).
- On the Setup page, a long table or index name wraps onto the next line on a phone instead of running off the edge or being cut.

## 1.8.0

- Dev mode (`--dev`, or `dev: true`): for a developer on their own machine, everything the guesses hide is shown (marked "hidden by default"), every change is allowed (write queries, structure, import, emptying), superusers may log in, and only this machine can reach it. A "Dev mode" mark sits in the sidebar.
- Download as SQL reads every table at one moment (PostgreSQL, MySQL, SQLite; SQL Server where snapshot reads are allowed, otherwise the file says it read table by table), and the whole-database file makes the views again too.
- Full backup on the Setup page, where pg_dump or mysqldump is installed next to Universal Admin, or the file itself for SQLite.
- Load a .sql file, on the Setup page: a Download as SQL file (or any plain script) runs as a whole on one connection, so it loads back as it was; it asks first, needs query: write, and every page shows the result at once.
- Big tables download whole: a download (Excel, CSV, SQL, full backup) or an upload (.sql file, CSV import) that keeps moving is no longer cut off after a minute, so a million-row table on a slow phone arrives complete; a table's CSV has every row (it stopped at 100,000), and an Excel file stops at Excel's own limit of 1,048,576 rows with a last row saying so.
- The Structure page changes a column's type (PostgreSQL, MySQL keeping its default and comment, SQL Server; SQLite can't in place) and lists the table's triggers. The Setup page lists procedures, functions and triggers.
- Generate SQL, on the query page: a ready SELECT, INSERT, UPDATE or DELETE for the table you pick, in the database's own SQL; each table's menu has Query this table.
- The query history keeps the last 100 runs, each with when, how long and what came back (rows, rows changed, or the error), and can be searched.
- The Diagram's Tables picker: all tables, or the ones you tick (several at once), plus "Just these", "+1 step" or "+2 steps", and Reset back to the start view.
- See on the diagram, in each table's menu: the diagram opens on that table and the tables one link from it.
- Polymorphic links (Rails' `commentable_type` + `commentable_id`, Laravel's morphs): the id reads "Review #10" and opens that row, and its form field links there too. The class name in the type column is matched to the table it lives in.
- The query page: tools for the script on the left, Explain, Run all and Run on the right; its result, the history and what's running in the database are tabs under it, and running something comes back to the result.
- Procedures, functions and triggers read the same on the Setup page and a table's Structure page: each row opens on its code, with a chevron; on Setup, triggers are grouped by their table, which opens its Structure page.
- The Structure page lists columns like its indexes, the name over its type and notes, with Rename, Change type and Delete in each one's menu, so they're in reach on a phone; it has a Back link to the table's list.
- What the config turns off shows greyed out with a note saying how to turn it on (the Setup page's buttons, a table menu's Import and Empty), instead of being hidden; form buttons are never greyed out before you start, they say what's missing under the field.
- Side panels (Add a column, New table and the like) put Cancel first and the main action last, put the cursor in the first field, and say what's missing when the button is pressed too early instead of greying it out.
- "View setup" is now just "Setup": it has actions now.
- A table's menu is in a clearer order (working with the table, then files in and out, then emptying it, set apart), and page buttons wrap on a phone instead of running off the screen.
- The sidebar's foot is one card: a user icon as tall as the two lines beside it, who's logged in (or "No login") with a DEV mark in dev mode, the version below, and Log out as an icon; the version now shows straight after logging in.
- The query page's Excel and CSV downloads sit beside a result that has rows, in one Download menu, and download the statement that made it.
- Use with AI: one Select all checkbox, and each Copy is a small icon in its box's corner.
- Done, copied, saved and true show in the app's blue instead of green; on the Setup page, a value from your config is blue and one worked out from a name is in italics.
- A confirmation that shows SQL keeps it in its own box, which scrolls when long, so Cancel and the action stay on screen.
- An icon beside a long name keeps its size.
- Back never goes round in a loop: a link to a page already behind you (a customer, its order, the order's customer) goes back to it, and its Back carries on from there. A polymorphic field's Open link keeps the way back too.
- On a phone, a tap on the dimmed area beside an open menu only closes it; it used to also open whatever was underneath (a table, a row).
- A refused structure change says why: it takes the table owner's rights; and in the side panel the error shows once.
- A record's tabs past the 12th show their rows (a user with 39 related tables showed nothing under Memberships).
- Run, in a script of several statements, says it ran one: "Ran 1 of 2 statements, the one at your cursor. Run all runs every one."
- When the program behind a proxy or tunnel has stopped (502 to 504, Cloudflare's 52x and 530), the message says so in words.
- Procedures, functions and triggers, and a table's Triggers, say "None yet" instead of hiding.
- Links are the app's blue, not the CSS library's default purple.

## 1.7.1

- A disabled button's border fades with its fill (the Run it button in Add an index kept a full-colour border): built on Alloy CSS 1.5.2.
- The link picker shows each row's key as "#12", as search results do, so it doesn't read like a count.

## 1.7.0

- A Structure page for each table (its list's menu): columns, types and indexes; with query: write, add, rename and delete columns and indexes, rename or delete the table, and make new tables from the Setup page. Each change shows the SQL it runs, in the database's own words, and runs with the account's own rights.
- A table made, changed or dropped on the query page shows on every page at once, no restart needed.

## 1.6.0

- Download as SQL: a table (its list's menu) or the whole database (the Setup page) as a .sql file that makes it again in an empty database of the same kind, structure and every row. Only where the query page is on, since it reads every column the same way.
- A Diagram page (in the sidebar): every table as a box of its columns, a line for each link, tables others point to on the left. Pointing at a table lights up its links, its name opens it, big databases start with keys and links only, and it zooms. With more than 30 tables it starts on the most-linked table and the tables it links with, one or two steps out: clicking a table moves there, its arrow opens it, and Show all draws everything.

## 1.5.1

- Picking a linked row shows each row's key beside its name, in the list and in the field once picked, so two rows with the same name (two customers called Aisha Rahman) can be told apart before saving. Typing a key finds its row.

## 1.5.0

- `servers:` in the config lists the servers people pick from at login, of any types (PostgreSQL, MySQL, SQL Server), by name. Only those can be reached, so it can be opened to the network; `--db` picks one and skips the list.
- With no address, SQLite is a type at login too: one File box for its path, and the file opens straight away. A missing file is never made.
- The config's JSON Schema accepts SQL Server addresses (sqlserver://, mssql://).
- The login with no address names its boxes Type and Address (a server is both).

## 1.4.0

- Started with no address and no config file, it asks at login for the database type (PostgreSQL, MySQL or SQL Server) and the server too, as Adminer does, so one running copy reaches any of your servers. It stays for this machine only, like the typed-server mode.

## 1.3.1

- A Use with AI page (in the sidebar and on the home page): copy the tables you pick, as text for any AI, and the ready command and settings to connect Claude Code, Claude Desktop or Cursor read-only. Copy for AI moved there from the query page, whose buttons now act only on its own tab.
- The query editor suggests columns of every table while the statement names none yet, and Ctrl+Space lists names wherever the cursor is.

## 1.3.0

- `universal-admin mcp`: AI tools that speak MCP (Claude Code, Claude Desktop, Cursor) read the database through the admin, read-only: list tables, describe one, list and search rows with links named, get a row, run a SELECT. The config's hidden tables and columns stay hidden, the account's own rights apply, and superuser accounts are refused unless allowed.
- Excel downloads: a list (as filtered, every row) and a query's result download as a real .xlsx file, numbers as numbers, the header bold and kept in view, each link's name beside its id. CSV stays.
- The query editor suggests table and column names as you type: tables after FROM or JOIN, a table's columns after its name or alias and a dot, the statement's columns anywhere else. Arrows move, Tab or Enter picks.
- Copy for AI on the query page: the tables and columns your account can see (types, keys, links, choices, comments; hidden columns left out), to paste into an AI so it writes SQL for this database without being given any access.

## 1.2.0

- SQL Server: point it at `sqlserver://ana:secret@localhost/shop`. Everything works as on the other databases: links by name, choices read from CHECK lists, column comments as help, logins with database accounts, the People page (a login and a user per account), the query page and running queries with Stop.
- A text column whose CHECK lists the values it allows (status IN ('placed', 'paid', 'refunded')) is a choice of those values, on SQLite, MySQL and Postgres alike, so a typo can't reach the database.
- A write the database refuses for a CHECK is said on the field the rule is about (Total: not allowed by the database's rule: total > 0), instead of the raw "CHECK constraint failed" message.
- Every way into a record comes back the same way: the back link returns to the filtered list, the view, the page a link was clicked on, the search on Home, or the parent's tab it was opened from, and says where (Back to Brand book 2026), step by step back to where you started. A list opened from a record (Open as a list) leads back to it too. The search on Home is kept in the address.
- Opening a page starts it at the top, instead of as far down as the list was scrolled; the browser's back button returns to where the list was left.
- Built on Alloy CSS 1.5.1.
- Duplicate leaves unique fields (a name, an email, a code) empty, since the copy can't share them, and says so above the form. Columns unique only together (an aisle and a shelf) are copied, with a note to change at least one; when every field is unique, the note says nothing could be copied.
- A write that repeats a set of columns unique together says so on each of them (Another row has the same Aisle and Shelf.).
- A value that must be unique and is already taken is said on its field, with the value (for example: Another row already has "Banana bread".), instead of a general message. In the browser version on universaladmin.dev/try it read "database error: products.name".

## 1.1.0

- Record pages have a Reset button while there are unsaved changes: it puts them back, and the toast offers Undo.
- A table without a name-like column no longer shows its links by a state everyone shares (every order read "paid"): it uses a text column that tells rows apart (a unique one first, never one that can be empty), or else the row's number.
- Changing a link cell far to the right of a wide list no longer throws the list back to its left edge: the suggestions float above the page instead.
- In a list where cells can be changed in place, double-clicking one that can't (an id, a created date) no longer opens the whole row: the list stays where it is and says why that cell can't be changed.
- The query page's tab menu shows only when there is more than one tab to close.
- Built on Alloy CSS 1.5.0: its fonts come with the kit, and buttons that look like links use its own style.

## 1.0.1

- The app now shows its own font, Plus Jakarta Sans, from the program itself; before, everyone saw their system's font.
- SQLite columns declared `TINYINT(1)`, as Laravel writes `boolean()`, are yes or no, as on MySQL.
- In a Laravel database, Laravel's own `cache`, `jobs` and `sessions` tables are hidden like its other bookkeeping tables (only when they have Laravel's shape, so a job board's `jobs` stays).
- A foreign key that points at a table that isn't there (SQLite allows it) no longer stops the admin from starting: the column shows its plain value.
- Built on Alloy CSS 1.4.0.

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
