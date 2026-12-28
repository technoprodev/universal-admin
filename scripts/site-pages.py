"""Writes the site's guide pages (site/rails/, site/laravel/, site/django/,
site/deploy/) from one template, so their header, footer and look can't
drift apart. Run it after changing this file, and commit what it writes:

    python3 scripts/site-pages.py

Every claim here is true of the program on main and checked on the guide's
sample (/try/?sample=rails and so on, from try/frameworks.py); the pictures
come from web/scripts/guide-shots.mjs.
"""
import html
import os
import re

ROOT = os.path.join(os.path.dirname(__file__), "..", "site")
GH = "https://" + "git" + "hub.com/technoprodev/universal-admin"


def code(text):
    return f'<pre class="bg-inverse text-inverse rounded-8 padding-20 margin-bottom-16"><code>{html.escape(text.strip())}</code></pre>'


def table(rows, head=("It sees", "It does")):
    # On a phone each row becomes a small card (Alloy's table-stack-sm): the
    # first cell as its heading, the second below it, instead of a table
    # that scrolls sideways.
    body = "".join(f'<tr><td class="width-1-3 width-100-sm text-primary font-weight-600">{a}</td><td class="width-100-sm">{b}</td></tr>' for a, b in rows)
    return f'''<div class="border border-subtle rounded-8 margin-bottom-24" role="region" aria-label="{head[0] or head[1]}">
        <table class="table table-compact table-stack-sm text-body-2">
          <thead><tr><th class="text-left text-body-3 font-weight-500 text-muted">{head[0]}</th><th class="text-left text-body-3 font-weight-500 text-muted">{head[1]}</th></tr></thead>
          <tbody class="text-secondary">{body}</tbody>
        </table>
      </div>'''


def h2(text):
    return f'<h2 class="h5 font-weight-700 text-primary margin-top-40 margin-bottom-12">{text}</h2>'


def p(text, cls="text-body-1 text-secondary margin-bottom-16"):
    return f'<p class="{cls}">{text}</p>'


def page(slug, title, description, h1, lead, body, sample=None, shot=None, shot_alt=""):
    buttons = []
    if sample:
        buttons.append(f'<a href="/try/?sample={sample}" class="button bg-primary-1 border-primary-1 text-white hover-bg-primary-2 font-weight-600 padding-x-20">Open the {sample.capitalize()} sample in your browser</a>')
    buttons.append('<a href="/#start" class="button bg-raised border-subtle text-primary hover-bg-surface font-weight-600 padding-x-20">Get Universal Admin</a>')
    picture = f'<img src="/images/guides/{shot}.png" width="1280" height="796" alt="{html.escape(shot_alt)}" class="rounded-8 border border-subtle shadow-2 margin-bottom-12" loading="lazy">' if shot else ""
    return f'''<!doctype html>
<!-- Written by scripts/site-pages.py: change that file, not this one. -->
<html lang="en" class="scrollbar-thin">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="color-scheme" content="light dark">
  <title>{html.escape(title)}</title>
  <meta name="description" content="{html.escape(description)}">
  <link rel="canonical" href="https://universaladmin.dev/{slug}/">
  <meta property="og:url" content="https://universaladmin.dev/{slug}/">
  <meta property="og:type" content="article">
  <meta property="og:site_name" content="Universal Admin">
  <meta property="og:title" content="{html.escape(title)}">
  <meta property="og:description" content="{html.escape(description)}">
  <meta property="og:image" content="https://universaladmin.dev/images/card.png">
  <meta name="twitter:card" content="summary_large_image">
  <link rel="icon" href="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E%3Crect width='32' height='32' rx='6' fill='%23125182'/%3E%3Ctext x='16' y='22' font-family='sans-serif' font-size='18' font-weight='700' fill='white' text-anchor='middle'%3EU%3C/text%3E%3C/svg%3E">
  <link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/@alloyhtml/css@1.5.0/dist/fonts/fonts.css">
  <link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/@alloyhtml/css@1.5.0/dist/alloy.min.css">
  <link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/@alloyhtml/css@1.5.0/dist/themes/dark.min.css" media="(prefers-color-scheme: dark)">
  <style>
    :root {{
      --brand-primary-1: hsl(205, 75%, 28%);
      --brand-primary-2: hsl(205, 78%, 24%);
      --brand-primary-light-1: hsl(205, 70%, 96%);
      --brand-dark-primary-1: hsl(205, 50%, 62%);
      --brand-dark-primary-2: hsl(205, 55%, 70%);
      --brand-dark-on-primary: hsl(205, 30%, 8%);
      --control-radius: 6px;
    }}
    pre, code {{ font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 13px; }}
    pre {{ margin: 0; overflow-x: auto; white-space: pre; line-height: 1.6; }}
    img {{ display: block; width: 100%; height: auto; }}
  </style>
</head>
<body class="bg-base">
{header()}
<main class="container-960 padding-x-24 padding-x-16-sm padding-top-60 padding-top-40-sm padding-bottom-60">
  <h1 class="h3 h4-sm font-weight-700 text-primary margin-bottom-12">{h1}</h1>
  <p class="text-body-1 text-secondary margin-bottom-24">{lead}</p>
  <div class="flex flex-wrap flex-gap-8 margin-bottom-32">{"".join(buttons)}</div>
  {picture}
  {body}
</main>
{footer()}
{MENU_SCRIPT}</body>
</html>
'''


def guess_note():
    return p('Every guess is only a default. When one is wrong, <code>universal-admin init</code> writes a config file from your database, one line per column, and a line in it changes the guess. <a class="a text-primary-1" href="' + GH + '#the-app">Every setting</a> is in the README.', "text-body-2 text-secondary margin-bottom-16")


GUIDES = [('/rails/', 'Rails'), ('/laravel/', 'Laravel'), ('/django/', 'Django'), ('/deploy/', 'Deploy'), ('/adminer/', 'Coming from Adminer'), ('/dbeaver/', 'Coming from DBeaver'), ('/phpmyadmin/', 'Coming from phpMyAdmin'), ('/security/', 'How logins stay safe')]
LINK = 'class="a a-color-reset text-secondary hover-text-primary"'
ITEM = 'class="a a-color-reset block padding-x-12 padding-y-8 rounded-8 text-body-2 text-primary hover-bg-surface"'
SHEET_ITEM = 'class="a a-color-reset block padding-x-16 padding-y-12 rounded-8 text-body-1 text-primary hover-bg-surface"'


def header(sections=()):
    """The one header of every page. Only links that go somewhere (no jumps
    within a page, which made the rest read as jumps too): Guides and Deploy,
    GitHub, and Try it live as the one button that stands out. On a phone:
    Try it live and a Menu sheet with the guides one by one."""
    TRY = 'class="button button-sm bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600 padding-x-12 margin-left-auto-sm"'
    sheet = ''.join(f'\n      <a href="{h}" {SHEET_ITEM}>{t}</a>' for h, t in [('/guides/', 'All guides')] + GUIDES + [(GH, 'GitHub')])
    return f'''<header class="sticky top-0 z-3 bg-raised border-bottom border-subtle">
  <!-- Written by scripts/site-pages.py: the same header on every page. -->
  <div class="container-1320 flex flex-items-center flex-gap-16 padding-x-24 padding-x-16-sm padding-y-12">
    <a href="/" class="a a-color-reset flex flex-items-center flex-gap-8 text-primary">
      <span class="inline-flex flex-items-center flex-justify-center size-28px rounded-4 bg-primary-1 text-white font-weight-700 text-body-2" aria-hidden="true">U</span>
      <span class="font-weight-700">Universal Admin</span>
    </a>
    <nav class="flex flex-items-center flex-gap-20 margin-left-auto text-body-2 hidden-sm" aria-label="Site">
      <a href="/guides/" {LINK}>Guides</a>
      <a href="/deploy/" {LINK}>Deploy</a>
      <a href="{GH}" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface font-weight-600 padding-x-12 flex flex-items-center flex-gap-4"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><path d="M12 3l2.8 5.7 6.2.9-4.5 4.4 1 6.2L12 17.3 6.5 20.2l1-6.2L3 9.6l6.2-.9z"/></svg> GitHub <span data-stars hidden class="text-muted font-weight-500"></span></a>
    </nav>
    <a href="/try/" {TRY} style="white-space: nowrap" data-try><span class="hidden-sm">Try it live</span><span class="hidden-sm-greater">Try it</span></a>
    <!-- On a phone the links above are hidden: this button opens them as a sheet (Alloy's popover menu). -->
    <button type="button" popovertarget="site-menu" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface font-weight-600 padding-x-12 hidden-sm-greater" aria-label="Menu">Menu</button>
    <nav id="site-menu" popover class="menu padding-8 bg-raised border border-subtle rounded-12 shadow-3" aria-label="Site">{sheet}
    </nav>
  </div>
</header>'''


def footer():
    """The one footer of every page: the name and licence with the credits on
    one side, the two pages the header doesn't list and a way to report a
    problem (a GitHub issue form) on the other. GitHub is in the header;
    nobody reads a changelog from a footer."""
    return f'''<footer class="border-top border-subtle">
  <!-- Written by scripts/site-pages.py: the same footer on every page. -->
  <div class="container-1320 flex flex-wrap flex-items-center flex-justify-between flex-gap-x-16 flex-gap-y-4 padding-x-24 padding-x-16-sm padding-y-20 text-body-3 text-muted">
    <span>Universal Admin · MIT license · Built with Go, Vue and <a class="a text-secondary" href="https://alloyhtml.com">Alloy CSS</a></span>
    <span><a class="a text-secondary" href="/adminer/">Coming from Adminer</a> · <a class="a text-secondary" href="/dbeaver/">Coming from DBeaver</a> · <a class="a text-secondary" href="/phpmyadmin/">Coming from phpMyAdmin</a> · <a class="a text-secondary" href="/security/">How logins stay safe</a> · <a class="a text-secondary" href="{GH}/issues/new?template=bug.yml">Report a problem</a> · <a class="a text-secondary" href="mailto:support@universaladmin.dev">support@universaladmin.dev</a></span>
  </div>
</footer>'''


# Umami: visits without cookies, and the clicks worth counting, named by
# where they go so the pages need no attributes. Only universaladmin.dev counts.
ANALYTICS = """<!-- analytics:start -->
  <script defer src="https://cloud.umami.is/script.js" data-website-id="a86d3783-f312-4c9a-9d7a-ff48b7105907" data-domains="universaladmin.dev"></script>
  <script>
    // Written by scripts/site-pages.py. Clicks: trying it (and from which
    // button), a download, GitHub. Video: a play, and watching to the end.
    const track = (name, data) => window.umami && umami.track(name, data)
    addEventListener('click', (e) => {
      const a = e.target.closest('a[href]')
      if (!a) return
      const url = new URL(a.href, location.href), from = a.innerText.trim().replace(/\\s+/g, ' ').slice(0, 40)
      if (url.host === location.host && url.pathname === '/try/' && location.pathname !== '/try/') track('Try it', { from, sample: url.searchParams.get('sample') || 'none' })
      else if (url.host.endsWith('github.com') && url.pathname.includes('/releases/download/')) track('Download', { file: url.pathname.split('/').pop() })
      else if (url.host.endsWith('github.com')) track('GitHub', { from })
    })
    // A tap outside an open menu sheet only closes it: its click would
    // otherwise land on the link behind.
    let swallowUntil = 0
    addEventListener('pointerdown', (e) => { swallowUntil = [...document.querySelectorAll('[popover]:not([popover="manual"])')].some((p) => p.matches(':popover-open') && !p.contains(e.target)) && !e.target.closest('[popovertarget]') ? Date.now() + 700 : 0 }, true)
    addEventListener('click', (e) => { if (Date.now() < swallowUntil) { swallowUntil = 0; e.preventDefault(); e.stopPropagation() } }, true)
    addEventListener('play', (e) => { const v = e.target.dataset && e.target.dataset.umamiVideo; if (v && e.target.currentTime < 1) track('Play video', { video: v }) }, true)
    addEventListener('ended', (e) => { const v = e.target.dataset && e.target.dataset.umamiVideo; if (v) track('Video watched', { video: v }) }, true)
    // The repo's stars beside each GitHub link marked data-stars, once there
    // are some; asked of GitHub once per visit.
    addEventListener('DOMContentLoaded', async () => {
      const spots = document.querySelectorAll('[data-stars]')
      if (!spots.length) return
      let n
      try { n = Number(sessionStorage.getItem('ua-stars')) } catch {}
      if (!n) {
        try { n = (await (await fetch('https://api.github.com/repos/technoprodev/universal-admin')).json()).stargazers_count } catch {}
        try { if (n) sessionStorage.setItem('ua-stars', n) } catch {}
      }
      if (n > 0) spots.forEach((s) => { s.textContent = n.toLocaleString(); s.hidden = false })
    })
  </script>
  <!-- analytics:end -->"""


def put_analytics(html):
    """Writes ANALYTICS into a page's head: between its markers, or before </head>."""
    a, b = html.find('<!-- analytics:start -->'), html.find('<!-- analytics:end -->')
    if a != -1:
        return html[:a] + ANALYTICS + html[b + len('<!-- analytics:end -->'):]
    return html.replace('</head>', '  ' + ANALYTICS + '\n</head>', 1)


MENU_SCRIPT = '''<script>
  // A link in a menu jumps on the page or to another one; close the menu so it doesn't stay on top.
  document.querySelectorAll('#site-menu a').forEach((a) => a.addEventListener('click', () => a.closest('[popover]').hidePopover()))
</script>
'''


FRAMEWORKS = [
    ('rails', 'Rails', 'Links from user_id even without foreign keys, has_secure_password hidden, counter caches read-only, schema_migrations out of the way.', 'A Rails store page: its owner by name, its products in a tab'),
    ('laravel', 'Laravel', 'Links from constrained() keys, passwords and remember tokens hidden, boolean() as yes or no, cache, jobs and sessions out of the way.', 'A Laravel user with their comments and posts in tabs'),
    ('django', 'Django', 'ForeignKeys shown by name, auth_user passwords hidden, django_migrations and sessions out of the way. No ModelAdmin to write.', "A Django poll's choices, each showing its question"),
]


def framework_cards(heading_level='h3'):
    """The Rails, Laravel and Django cards: on the landing page and on /guides/.
    Each card reads its guide; the button opens that guide's sample in the
    browser (/try/?sample=...)."""
    out = []
    for slug, name, line, alt in FRAMEWORKS:
        out.append(f'''      <div class="width-1-3 width-100-md margin-bottom-24">
        <div class="bg-raised border border-subtle rounded-12 overflow-hidden height-100 flex flex-column">
          <a href="/{slug}/" class="a a-color-reset block"><img src="/images/guides/{slug}.png" width="1280" height="796" alt="{html.escape(alt)}" loading="lazy" class="border-bottom border-subtle"></a>
          <div class="padding-20 flex flex-column grow-1">
            <{heading_level} class="text-body-1 font-weight-700 text-primary margin-bottom-8"><a href="/{slug}/" class="a a-color-reset">{name}</a></{heading_level}>
            <p class="text-body-2 text-secondary margin-bottom-16 grow-1">{line}</p>
            <div class="flex flex-wrap flex-gap-8">
              <a href="/try/?sample={slug}" class="button button-sm bg-primary-1 border-primary-1 text-white hover-bg-primary-2 font-weight-600 padding-x-12">Open the sample</a>
              <a href="/{slug}/" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface font-weight-600 padding-x-12">Read the guide</a>
            </div>
          </div>
        </div>
      </div>''')
    return '<div class="flex flex-wrap flex-gutter-16">\n' + '\n'.join(out) + '\n    </div>'


def more_cards():
    rows = [('/deploy/', 'Run it on a server', 'systemd, Docker, Compose, Kamal, and HTTPS in front.'),
            ('/adminer/', 'Coming from Adminer', 'Where each familiar thing lives, and when Adminer is still the better tool.'),
            ('/dbeaver/', 'Coming from DBeaver', 'Where DBeaver\'s familiar things live, what Universal Admin adds, and what each is better at.'),
            ('/phpmyadmin/', 'Coming from phpMyAdmin', 'Where phpMyAdmin\'s familiar things live, what Universal Admin adds, and when phpMyAdmin is the better tool.'),
            ('/security/', 'How logins stay safe', 'Database accounts, the database checks the password, and what it refuses.')]
    out = ''.join(f'''
      <a href="{h}" class="a a-color-reset width-50 width-100-md margin-bottom-16 block"><span class="block bg-raised border border-subtle rounded-12 padding-20 height-100 hover-bg-surface"><span class="block text-body-1 font-weight-700 text-primary margin-bottom-4">{t}</span><span class="block text-body-2 text-secondary">{d}</span></span></a>''' for h, t, d in rows)
    return '<div class="flex flex-wrap flex-gutter-16">' + out + '\n    </div>'

PAGES = {}

PAGES["rails"] = page(
    "rails",
    "An admin for your Rails app's database · Universal Admin",
    "Point Universal Admin at your Rails app's database: links by name, has_secure_password hidden, timestamps filled in, schema_migrations out of the way. No gem, no routes, no code in your app.",
    "An admin for your Rails app's database",
    "Point Universal Admin at the database your Rails app already uses. It reads Rails' conventions on its own, so your team sees names instead of ids from the first run. No gem, no routes, no code added to your app.",
    "\n  ".join([
        h2("Run it"),
        p("New Rails apps keep their development database in <code>storage/</code>. Point the admin at it, or at your Postgres or MySQL database:"),
        code("""
./universal-admin --db sqlite:./storage/development.sqlite3
./universal-admin --db postgres://localhost/myapp_development
"""),
        h2("What it reads from a Rails app"),
        table([
            ("<code>user_id</code> with no foreign key, and a <code>users</code> table", "A link that shows the user's name, picked by typing it. The user's page gets a tab of the rows that point to it. (Rails apps often skip foreign keys; the name is enough.)"),
            ("<code>password_digest</code> from has_secure_password", "Hidden: never read, never written"),
            ("<code>created_at</code>, <code>updated_at</code>", "Filled in on save, shown read-only"),
            ("<code>products_count</code> from counter_cache", "Read-only: your app keeps that count"),
            ("<code>schema_migrations</code>, <code>ar_internal_metadata</code>", "Hidden"),
            ("<code>commentable_type</code> and <code>commentable_id</code> (polymorphic)", "The id reads \"Review #10\" and opens that row; the type says which table"),
        ]),
        p("Rails enums stored as integers show as numbers until you name them, in one line of the config:"),
        code("""
databases:
  development:
    tables:
      products:
        columns:
          status: {type: enum, options: [{value: 0, label: Draft}, {value: 1, label: Published}, {value: 2, label: Archived}]}
"""),
        guess_note(),
        h2("Next to your app in production"),
        p("With Kamal, add it as an accessory. Leave the password out of the database URL, so people log in with their own database accounts, and give it a key for their logins in <code>.kamal/secrets</code>:"),
        code("""
accessories:
  admin:
    image: ghcr.io/technoprodev/universal-admin:latest
    host: 192.168.0.1
    port: "127.0.0.1:8080:8080"
    cmd: --db postgres://myapp-db/myapp_production
    env:
      secret:
        - UA_SESSION_SECRET
"""),
        p('More ways to run it on a server, and how to put it behind HTTPS: <a class="a text-primary-1" href="/deploy/">Deploy</a>.', "text-body-2 text-secondary"),
    ]),
    sample="rails", shot="rails", shot_alt="A Rails store's page: its owner shown by name, and a tab of its products",
)

PAGES["laravel"] = page(
    "laravel",
    "An admin for your Laravel app's database · Universal Admin",
    "Point Universal Admin at your Laravel app's database: links from foreignId()->constrained(), passwords and remember tokens hidden, Laravel's own tables out of the way. No package, no panel to write.",
    "An admin for your Laravel app's database",
    "Point Universal Admin at the database your Laravel app already uses. It reads the foreign keys your migrations declare and Laravel's naming, so your team gets a clear admin without a package or a resource class per model.",
    "\n  ".join([
        h2("Run it"),
        p("A new Laravel app keeps its SQLite database in <code>database/</code>; MySQL and Postgres work the same way:"),
        code("""
./universal-admin --db sqlite:./database/database.sqlite
./universal-admin --db mysql://root@127.0.0.1:3306/laravel
"""),
        h2("What it reads from a Laravel app"),
        table([
            ("<code>foreignId('user_id')->constrained()</code>", "A link that shows the user's name; the user's page gets tabs of their posts and comments, with counts"),
            ("<code>password</code>, <code>remember_token</code>", "Hidden: never read, never written"),
            ("<code>created_at</code>, <code>updated_at</code>", "Filled in on save, shown read-only"),
            ("<code>email_verified_at</code>", "A date and time, shown in each viewer's own time"),
            ("<code>boolean()</code> columns (<code>tinyint(1)</code>)", "Yes or No, settable on many rows at once"),
            ("A pivot table such as <code>category_post</code>", "A linking table, out of the sidebar until you ask for it"),
            ("<code>migrations</code>, <code>failed_jobs</code>, <code>password_reset_tokens</code>, <code>personal_access_tokens</code>, <code>job_batches</code>, <code>cache_locks</code>; and <code>cache</code>, <code>jobs</code>, <code>sessions</code> when they have Laravel's shape", "Hidden"),
        ]),
        guess_note(),
        h2("Next to your app in production"),
        p('Run it on the same server, with the database URL your app uses minus the password, so people log in with their own database accounts. Docker, systemd and HTTPS: <a class="a text-primary-1" href="/deploy/">Deploy</a>.'),
    ]),
    sample="laravel", shot="laravel", shot_alt="A Laravel user's page: name and email, and tabs of their comments and posts",
)

PAGES["django"] = page(
    "django",
    "An admin for your Django app's database · Universal Admin",
    "Point Universal Admin at your Django project's database: ForeignKeys as links by name, passwords hidden, Django's bookkeeping tables out of the way. Nothing to register, no ModelAdmin to write.",
    "An admin for your Django app's database",
    "Django's admin is great once you write a ModelAdmin for each model. Universal Admin needs none: point it at your project's database and every table is there, read the way a person would read it.",
    "\n  ".join([
        h2("Run it"),
        p("A new Django project keeps its SQLite database next to <code>manage.py</code>:"),
        code("""
./universal-admin --db sqlite:./db.sqlite3
./universal-admin --db postgres://localhost/mysite
"""),
        h2("What it reads from a Django project"),
        table([
            ("A <code>ForeignKey</code> (<code>question_id</code>)", "A link that shows the question's text; the question's page gets a tab of its choices, with a count"),
            ("<code>auth_user.password</code>", "Hidden: never read, never written"),
            ("<code>django_migrations</code>, <code>django_session</code>, <code>django_content_type</code>, <code>django_admin_log</code>", "Hidden"),
            ("Tables named <code>app_model</code> (<code>polls_choice</code>)", "Labelled \"Polls choice\"; one line of config renames it"),
        ]),
        p("Renaming a table and a column:"),
        code("""
databases:
  db:
    tables:
      polls_choice:
        label: Choices
        columns:
          choice_text: {label: Choice}
"""),
        guess_note(),
        h2("Next to your app in production"),
        p('Run it beside your project with the database URL minus the password, so people log in with their own database accounts. Docker, systemd and HTTPS: <a class="a text-primary-1" href="/deploy/">Deploy</a>.'),
    ]),
    sample="django", shot="django", shot_alt="A Django poll's choices, each showing its question's text",
)

PAGES["deploy"] = page(
    "deploy",
    "Run Universal Admin on a server · Universal Admin",
    "Run Universal Admin on a server for your whole team: one program as a service, Docker, Docker Compose, Kamal, and HTTPS behind Caddy or nginx.",
    "Run it on a server for your whole team",
    "It's one program: put it on a server, and everyone opens it in a browser and logs in with their own database account. The database checks the password, and each account's rights decide what that person sees and may change.",
    "\n  ".join([
        h2("The one rule"),
        p("Leave the password out of the database URL (<code>postgres://db.example.com/shop</code>), so people log in. With the password in the URL, nobody logs in, so the admin only answers on the machine it runs on, and refuses requests that come through a proxy."),
        h2("As a service (systemd)"),
        p("Put the program and a two-line config in a folder:"),
        code("""
# /opt/universal-admin/config.yaml
connect: postgres://localhost/shop
"""),
        code("""
# /etc/systemd/system/universal-admin.service
[Service]
ExecStart=/opt/universal-admin/universal-admin --config /opt/universal-admin/config.yaml
WorkingDirectory=/opt/universal-admin
Restart=always

[Install]
WantedBy=multi-user.target
"""),
        p("On its first start it writes the key for people's logins next to the config, as <code>.universal-admin-secret</code>, readable by its owner only, so logins survive restarts."),
        h2("Docker"),
        code("""
docker run -p 8080:8080 -e UA_SESSION_SECRET=change-me-to-32-or-more-characters \\
  ghcr.io/technoprodev/universal-admin --db postgres://db.example.com/shop
"""),
        p("In a container, set <code>UA_SESSION_SECRET</code> (32 characters or more), since the container's disk is thrown away. To use a config file, mount its folder at <code>/data</code>."),
        h2("Docker Compose, beside your database"),
        code("""
services:
  admin:
    image: ghcr.io/technoprodev/universal-admin:latest
    command: --db postgres://db/shop
    environment:
      UA_SESSION_SECRET: ${UA_SESSION_SECRET}
    ports:
      - "127.0.0.1:8080:8080"
    depends_on: [db]
  db:
    image: postgres:17
    environment:
      POSTGRES_DB: shop
      POSTGRES_PASSWORD: ${DB_PASSWORD}
"""),
        h2("Kamal"),
        p('As an accessory beside a Rails app: see <a class="a text-primary-1" href="/rails/">the Rails guide</a>.'),
        h2("HTTPS"),
        p("Put any reverse proxy in front. With Caddy, which gets the certificate by itself:"),
        code("""
admin.example.com {
  reverse_proxy 127.0.0.1:8080
}
"""),
        p("To serve it under a path such as <code>/admin/</code>, have the proxy strip that prefix and set <code>base_path: /admin/</code> in the config, so links and files point the right way."),
        p(f'Everything else (every setting, the config file, checking it with <code>universal-admin check</code>) is in <a class="a text-primary-1" href="{GH}#running-it-on-a-server">the README</a>.', "text-body-2 text-secondary"),
    ]),
)

PAGES["adminer"] = page(
    "adminer",
    "Coming from Adminer · Universal Admin",
    "Universal Admin is inspired by Adminer: one file, any of SQLite, MySQL, PostgreSQL or SQL Server, logins with database accounts. Where each familiar thing lives, and when Adminer is still the better tool.",
    "Coming from Adminer",
    "Universal Admin is inspired by Adminer, and keeps what makes it brilliant: one file, nothing to set up, people logging in with the database's own accounts. What it adds is for the people around you: names instead of ids, and forms that know a timestamp from a password.",
    "\n  ".join([
        h2("Where the familiar things are"),
        table([
            ("One PHP file you drop on a server", "One program you run: no PHP and no web server needed"),
            ("The login form: system, server, username, password, database", "The same login, asking only for what the address you start it with leaves out"),
            ("Select data, with search and sort", "Lists with search (also across linked names), sorting, and filters that count the rows behind each choice"),
            ("A foreign key's value, linking to its row", "The linked row's name, picked by typing it; each row also shows tabs of the rows that point to it"),
            ("Edit a row", "A form with an input for each kind of column; timestamps fill in, secrets stay hidden"),
            ("SQL command", "The query page, in tabs, read-only unless the config allows changes"),
        ], head=("In Adminer", "In Universal Admin")),
        h2("When Adminer is the better tool"),
        p("Universal Admin makes the everyday structure changes (new tables; adding, renaming, retyping and deleting columns and indexes), downloads and loads SQL, and backs up with pg_dump or mysqldump where they're installed. It doesn't edit views, triggers or procedures (it shows them), and it speaks SQLite, MySQL, MariaDB, PostgreSQL and SQL Server, where Adminer reaches more engines. For those jobs, keep Adminer close; the two get along fine on the same database."),
        h2("Try it on a file you have"),
        p('Drop a SQLite file on <a class="a text-primary-1" href="/try/">the try page</a> and it opens in your browser, nothing uploaded. For MySQL, PostgreSQL and SQL Server, <a class="a text-primary-1" href="/#start">download it</a>: it starts with one command.'),
    ]),
)

PAGES["phpmyadmin"] = page(
    "phpmyadmin",
    "Coming from phpMyAdmin · Universal Admin",
    "Universal Admin is a web-based database tool, in one file, for MySQL and MariaDB as well as PostgreSQL, SQLite and SQL Server. Where each familiar phpMyAdmin thing lives, what it adds for a team, and when phpMyAdmin is the better tool.",
    "Coming from phpMyAdmin",
    "phpMyAdmin has been the web tool for MySQL for more than twenty years. Universal Admin does the same everyday work, but it's one program with no PHP or web server to set up, it reads the links between tables so people see names instead of ids, and it also works with PostgreSQL, SQLite and SQL Server.",
    "\n  ".join([
        h2("Where the familiar things are"),
        table([
            ("Installing it next to PHP and a web server", "One program you run, or a Docker image: no PHP and no web server needed"),
            ("Log in with a MySQL account", "The same: people log in with their own database accounts, and the database's own rights decide what they see"),
            ("Browse, with search and sort", "Lists with search (also across linked names), sorting, and filters that count the rows behind each choice"),
            ("A foreign key's value", "The linked row's name, picked by typing it; each row also shows tabs of the rows that point to it"),
            ("Insert and Edit", "A form with an input for each kind of column; timestamps fill in, password hashes stay hidden"),
            ("The SQL tab", "The query page, in tabs, suggesting table and column names; read-only unless the config allows changes"),
            ("Structure", "Each table's Structure page: add, rename, retype and delete columns and indexes, rename or delete the table"),
            ("Export and Import", "Download a list as Excel or CSV, or a table or the whole database as SQL; load a .sql file back, or add rows from a CSV"),
            ("The Designer", "The Diagram page: every table you can see, a line for each link"),
            ("User accounts", "The People page, for accounts allowed to manage accounts: who can do what, in words, per table or per column"),
            ("Processes", "Running queries on the query page, with Stop, when the config turns it on"),
        ], head=("In phpMyAdmin", "In Universal Admin")),
        h2("What it adds for your team"),
        table([
            ("What people see", "Names instead of ids, secrets such as password hashes hidden, timestamps filled in, without setting anything up"),
            ("Where", "Any browser, phones included"),
            ("More databases", "PostgreSQL, SQLite and SQL Server too, with the same screens"),
            ("AI tools", "Claude, Cursor and others can read the database through it, read-only"),
        ], head=("", "Universal Admin")),
        h2("When phpMyAdmin is the better tool"),
        p("phpMyAdmin goes much deeper into running a MySQL server: server variables and status, replication, editing triggers, procedures and events, and many more import and export formats. If that's your daily work, keep it. Universal Admin is for the everyday work on the data, by the people around you, and both can sit next to the same database."),
        h2("Try it on a file you have"),
        p('Drop a SQLite file on <a class="a text-primary-1" href="/try/">the try page</a> and it opens in your browser, nothing uploaded. For MySQL and MariaDB, <a class="a text-primary-1" href="/#start">download it</a>: it starts with one command.'),
    ]),
)

PAGES["dbeaver"] = page(
    "dbeaver",
    "Coming from DBeaver · Universal Admin",
    "Universal Admin is a web-based database tool, in one file: for you on your own machine, or for your whole team on a server. Where each familiar DBeaver thing lives, what it adds, and when DBeaver is the better tool.",
    "Coming from DBeaver",
    "DBeaver is a full database workbench for one person at a desk, and a very good one. Universal Admin is a database tool in the browser, in one file, used two ways: on your own machine, where dev mode shows and changes everything, or on a server, where the people around you, like support, ops or a manager, each log in with their own account. Many teams will use both.",
    "\n  ".join([
        h2("Where the familiar things are"),
        table([
            ("A connection per database", "One program per address (SQLite, MySQL, MariaDB, PostgreSQL or SQL Server); or no address, and the login asks for the type and server; or a list of servers in the config to pick from"),
            ("The data editor", "Lists with search (also across linked names), sorting, and filters that count the rows behind each choice; double-click a cell to change it"),
            ("A foreign key's value", "The linked row's name, picked by typing it, with its key beside it so two rows with the same name can't be mixed up"),
            ("The SQL editor", "The query page, in tabs, suggesting table and column names; read-only unless the config allows changes"),
            ("The ER diagram", "The Diagram page: every table you can see, a line for each link; pick tables and follow them a step or two out"),
            ("Export to CSV or Excel", "Download a list, as filtered, or a query's result as Excel or CSV"),
            ("Editing a table's structure", "Each table's Structure page: add, rename, retype and delete columns and indexes, rename or delete the table, or make a new one; each change shows its SQL before it runs"),
            ("Dumping and restoring", "Download a table or the whole database as SQL, and load such a file back; or a full backup with pg_dump or mysqldump where they're installed"),
            ("Triggers, procedures and functions", "Shown with their definitions, to read; changing one is a drop and create on the query page"),
        ], head=("In DBeaver", "In Universal Admin")),
        h2("What it adds for your team"),
        table([
            ("Who uses it", "A web page for the whole team, each person logging in with their own database account and its rights"),
            ("What they see", "Names instead of ids, secrets such as password hashes hidden, timestamps filled in, all without setting anything up"),
            ("Where", "Any browser, phones included; nothing to install on their computers"),
            ("AI tools", "Claude, Cursor and others can read the database through it, read-only, with hidden columns kept hidden"),
            ("What you run", "One small program, or nothing at all for a SQLite file, which opens right in the browser"),
            ("Two ways", "Dev mode on your own machine shows and changes everything; on a server, each person's account decides what they see"),
        ], head=("", "Universal Admin")),
        h2("When DBeaver is the better tool"),
        p("Universal Admin makes the everyday structure changes, not all of them: it doesn't compare schemas, move data between different kinds of databases, or edit procedures in a full editor, and it speaks five engines where DBeaver reaches many more. For that work, keep DBeaver close; both read the same database without getting in each other's way."),
        h2("Try it on a file you have"),
        p('Drop a SQLite file on <a class="a text-primary-1" href="/try/">the try page</a> and it opens in your browser, nothing uploaded. For MySQL, PostgreSQL and SQL Server, <a class="a text-primary-1" href="/#start">download it</a>: it starts with one command.'),
    ]),
)

PAGES["security"] = page(
    "security",
    "How logins stay safe · Universal Admin",
    "How Universal Admin keeps a team's access safe: people log in with their own database accounts, the database checks the password and enforces each account's rights, and an admin without logins only answers on its own machine.",
    "How logins stay safe",
    "Universal Admin has no users of its own and keeps no data of its own. People log in with their own database accounts, so the database stays the one place that decides who may see and change what.",
    "\n  ".join([
        h2("Logging in"),
        table([
            ("The password", "Checked by the database itself, not by Universal Admin"),
            ("What each person sees and may change", "The account's own rights in the database: a table it can't read isn't there for that person, and a change it may not make is refused"),
            ("Superuser accounts (<code>postgres</code>, <code>root</code>)", "Refused at the login page, unless the config says <code>allow_superuser: true</code>"),
            ("Wrong passwords", "After five for one account within ten minutes, further tries wait, so guessing through the page is slow"),
            ("The login itself", "A cookie holding the account, encrypted with a random key written once on the server (readable by its owner only); it can't be read by the page's scripts, and it ends after 12 hours"),
        ], head=("What", "How")),
        h2("An admin nobody logs in to"),
        p("When the database address carries the password, nobody logs in, so the address itself is the lock. Then the admin only answers on the machine it runs on: it refuses to listen where other machines can reach it, refuses requests that come through a proxy or tunnel, and refuses pages that address it under another site name, which stops a web page in your browser from reaching it."),
        h2("Changing data"),
        table([
            ("Forms and lists", "Changes go through requests a page on another site can't send (they must be JSON)"),
            ("The query page", "Read-only unless the config says <code>query: write</code>; then every statement runs read-only first, and one that would change data asks before running again"),
            ("The People page", "Only for accounts allowed to manage accounts; never changes your own account or a superuser; each change is confirmed in words first and written to the log"),
        ], head=("Where", "How")),
        p(f'More on accounts and running it on a server: <a class="a text-primary-1" href="{GH}#connecting">Connecting</a> in the README, and <a class="a text-primary-1" href="/deploy/">Deploy</a>. Found a problem? Please report it privately through GitHub\'s security advisories on the repository.', "text-body-2 text-secondary"),
    ]),
)

# The landing page keeps its own body; only its header and menu script come from here.
LANDING = os.path.join(ROOT, 'index.html')
land = open(LANDING).read()
a = land.index('<header class="sticky top-0 z-3')
b = land.index('</header>', a) + len('</header>')
land = land[:a] + header() + land[b:]
fa = land.index('<footer class="border-top border-subtle">')
fb = land.index('</footer>', fa) + len('</footer>')
land = land[:fa] + footer() + land[fb:]
land = re.sub(r"<script>\n  // A link in (the phone menu|a menu) jumps on the page.*?</script>\n", lambda m: MENU_SCRIPT, land, count=1, flags=re.S)
a2, b2 = land.find('<!-- frameworks:start -->'), land.find('<!-- frameworks:end -->')
if a2 != -1:
    land = land[:a2] + '<!-- frameworks:start -->\n    ' + framework_cards() + '\n    ' + land[b2:]
open(LANDING, 'w').write(put_analytics(land))
print('wrote site/index.html (header)')

PAGES["guides"] = page(
    "guides",
    "Guides · Universal Admin",
    "What Universal Admin makes of a Rails, Laravel or Django database, each with a sample to open in your browser; running it on a server; coming from Adminer or DBeaver; how logins stay safe.",
    "Guides",
    "What Universal Admin makes of your framework's database, each with a sample shaped like a real app that opens right in your browser. Then running it for your team.",
    "\n  ".join([
        h2("Your framework"),
        framework_cards(),
        h2("Running it"),
        more_cards(),
    ]),
)

for slug, text in PAGES.items():
    os.makedirs(os.path.join(ROOT, slug), exist_ok=True)
    with open(os.path.join(ROOT, slug, "index.html"), "w") as f:
        f.write(put_analytics(text))
    print("wrote site/%s/index.html" % slug)

# The try page's source (try-build.sh copies it into site/try): the same counting.
TRY = os.path.join(ROOT, "..", "try", "index.html")
try_page = open(TRY).read()
open(TRY, "w").write(put_analytics(try_page))
print("wrote try/index.html (analytics)")
