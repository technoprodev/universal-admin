<script setup>
import { computed, ref } from 'vue'
import { api } from '../api.js'
import { toast } from '../state.js'
import { optionLabel } from '../format.js'
import Icon from '../components/Icon.vue'
import ConfigMark from '../components/ConfigMark.vue'
import PageHeader from '../components/PageHeader.vue'

// How this admin is set up, in words, for reading only: the config file is
// the one place to change it. First the facts and a short summary, then
// every table, then the whole setup as YAML for whoever edits the file.
const setup = ref(null)
const error = ref('')
api.setup().then(
  (s) => (setup.value = s),
  (e) => (error.value = e.message),
)

const shown = computed(() => setup.value?.tables.filter((t) => !t.hidden) || [])
const hidden = computed(() => setup.value?.tables.filter((t) => t.hidden) || [])
const driverName = { sqlite: 'SQLite', mysql: 'MySQL', postgres: 'PostgreSQL' }
const plural = (n, one, many) => `${n.toLocaleString()} ${n === 1 ? one : many}`

// The summary: what the admin does with this database, in sentences.
const summary = computed(() => {
  const s = setup.value
  if (!s) return []
  const cols = shown.value.flatMap((t) => t.columns)
  const links = cols.filter((c) => c.relation)
  const guessedLinks = links.filter((c) => c.guessed.includes('relation'))
  const secrets = shown.value.flatMap((t) => t.columns.filter((c) => c.hidden && c.guessed.includes('hidden')))
  const stamps = cols.filter((c) => c.auto)
  const counters = cols.filter((c) => c.guessed.includes('readonly'))
  const fromConfig = s.tables.reduce((n, t) => n + t.config.length + t.columns.reduce((m, c) => m + c.config.length, 0), 0)
  const out = []
  out.push(
    `${plural(shown.value.length, 'table is', 'tables are')} shown` +
      (hidden.value.length ? `; ${plural(hidden.value.length, 'is', 'are')} hidden (${hidden.value.map((t) => t.name).join(', ')}).` : '.'),
  )
  if (links.length) {
    out.push(
      `${plural(links.length, 'column links', 'columns link')} to another table` +
        (guessedLinks.length ? `: ${(links.length - guessedLinks.length).toLocaleString()} by the database's own keys, ${guessedLinks.length.toLocaleString()} worked out from the column's name.` : ', all by the database’s own keys.'),
    )
  }
  if (stamps.length) out.push(`${plural(stamps.length, 'timestamp', 'timestamps')} (created_at, updated_at) ${stamps.length === 1 ? 'fills itself' : 'fill themselves'} in on save.`)
  if (counters.length) out.push(`${plural(counters.length, 'counter is', 'counters are')} read-only, since the app keeps them.`)
  if (secrets.length) out.push(`${plural(secrets.length, 'column that looks', 'columns that look')} secret ${secrets.length === 1 ? 'is' : 'are'} hidden.`)
  out.push({ read: 'The query page is read-only.', write: 'The query page may change data, after asking, where the account is allowed to.', off: 'There is no query page.' }[s.query])
  out.push(fromConfig ? `Your config file sets ${plural(fromConfig, 'thing', 'things')}; everything else comes from the database or was worked out from names.` : 'Your config file changes nothing yet: everything here comes from the database or was worked out from names.')
  return out
})

const widgetWords = {
  text: 'Text', textarea: 'Long text', number: 'Number', toggle: 'Switch', date: 'Date', datetime: 'Date and time',
  time: 'Time', select: 'Dropdown', relation: 'Search and pick', json: 'JSON text', none: 'Not editable',
}
const filterWords = { contains: 'Contains text', range: 'From–to', in: 'Pick several', equals: 'Is exactly', none: 'No filter' }

function permissionWords(p) {
  const can = [p.create && 'add', p.read && 'view', p.update && 'change', p.delete && 'delete'].filter(Boolean)
  const cannot = [!p.create && 'add', !p.update && 'change', !p.delete && 'delete'].filter(Boolean)
  return 'Can ' + (can.length ? can.join(', ') : 'nothing') + (cannot.length ? `. Can't ${cannot.join(', ')}.` : '.')
}

function columnLabel(t, name) {
  return t.columns.find((c) => c.name === name)?.label || name
}

function sortWords(t) {
  if (!t.sort.column) return 'Unsorted'
  return `${columnLabel(t, t.sort.column)}, ${t.sort.desc ? 'descending' : 'ascending'}`
}

// A table's columns in one line: "Email, First name, Last name and 38 more".
function columnPreview(t) {
  const names = t.columns.filter((c) => !c.hidden).map((c) => c.label)
  return names.length > 5 ? `${names.slice(0, 5).join(', ')} and ${names.length - 5} more` : names.join(', ')
}

function marks(t) {
  const config = t.config.length + t.columns.reduce((n, c) => n + c.config.length, 0)
  const guessed = t.guessed.length + t.columns.reduce((n, c) => n + c.guessed.length, 0)
  return { config, guessed }
}

const kindWords = {
  string: 'Text', text: 'Long text', int: 'Whole number', decimal: 'Number', bool: 'Yes or no', date: 'Date', datetime: 'Date and time',
  time: 'Time', enum: 'Choice', json: 'JSON', binary: 'File data', relation: 'Link',
}

// columnLines: what the admin makes of a column, one labelled line each,
// with where it came from: "config" (your file), "name" (worked out from
// the column's name) or "" (the database).
function columnLines(c) {
  const src = (setting) => (from(c, setting) ? 'config' : c.guessed.includes(setting) ? 'name' : '')
  const lines = [['Database type', c.db_type, '']]
  if (c.hidden) return [...lines, ['Shown', 'Hidden', src('hidden')]]
  lines.push(['View', kindWords[c.type] || c.type, src('type') || (c.relation ? src('relation') : '')])
  lines.push(['Input', widgetWords[c.widget] || c.widget, src('widget')])
  lines.push(['Filter', filterWords[c.filter] || c.filter, src('filter')])
  if (c.relation) lines.push(['Links to', `${c.relation.table}, showing ${c.relation.display}`, src('relation')])
  if (c.options?.length) lines.push(['Choices', c.options.map((o) => optionLabel(c, o.value)).join(', '), src('options')])
  if (c.auto) lines.push(['Fills itself', c.auto === 'created' ? 'When a row is added' : 'On every save', src('auto')])
  if (c.required) lines.push(['Required', 'Yes', src('required')])
  if (c.readonly && !c.auto) lines.push(['Read-only', 'Yes', src('readonly')])
  return lines
}
// What the admin works out from names when the database doesn't say; each
// can be turned off in the config.
const nameRules = [
  ['A *_id column with no foreign key, when a table of that name exists', 'Links to it', 'type: int'],
  ['created_at, updated_at', 'Fill themselves in', 'auto: none'],
  ['A *_count column', 'Read-only', 'readonly: false'],
  ['Names that look secret (password, token, digest)', 'Hidden', 'hidden: false'],
  ['Framework tables (schema_migrations and the like)', 'Hidden', 'hidden: false'],
]
const sourceClass = { config: 'text-green-dark-1 font-weight-600', name: 'text-blue-dark-1 font-weight-600', '': 'text-primary' }
const sourceTitle = { config: 'Set in your config file', name: 'Worked out from the name', '': 'From the database' }

const from = (item, setting) => item.config.includes(setting)

async function copyYAML() {
  try {
    await navigator.clipboard.writeText(setup.value.yaml)
    toast('Copied. Paste it into config.yaml and restart to use it.')
  } catch {
    toast("Your browser didn't allow copying. Select the text below instead.", 'error')
  }
}
</script>

<template>
  <div style="max-width: 960px">
    <PageHeader title="Setup">How this admin is set up, from your config file and your database. To change it, edit <code>config.yaml</code> and restart.</PageHeader>

    <div v-if="error" class="bg-red-light-1 text-red-dark-1 border border-subtle rounded-8 padding-x-16 padding-y-12 text-body-2">{{ error }}</div>
    <p v-else-if="!setup" class="text-body-2 text-muted">Loading...</p>

    <template v-else>
      <div class="flex flex-wrap bg-raised border border-subtle rounded-8 margin-bottom-24">
        <div class="width-1-3 width-100-sm padding-16">
          <div class="text-body-3 font-weight-600 text-muted margin-bottom-8">Database</div>
          <dl class="text-body-2 margin-0">
            <div class="flex flex-gap-8"><dt class="text-muted" style="width: 48px">Type</dt><dd class="margin-0 font-weight-600 text-primary">{{ driverName[setup.database.driver] }}</dd></div>
            <div class="flex flex-gap-8 min-width-0"><dt class="text-muted shrink-0" style="width: 48px">Name</dt><dd class="margin-0 font-weight-600 text-primary text-ellipsis min-width-0">{{ setup.database.name }}</dd></div>
          </dl>
        </div>
        <div class="width-1-3 width-100-sm padding-16">
          <div class="text-body-3 font-weight-600 text-muted margin-bottom-8">Who can log in</div>
          <template v-if="setup.login.mode === 'accounts'">
            <div class="text-body-2 font-weight-600 text-primary">Database accounts</div>
            <div class="text-body-3 text-muted">
              You're logged in as <code>{{ setup.login.account }}</code>. Everything here follows that account's rights in the database.
              <template v-if="setup.login.asks.includes('server')">People type the server too, so only this machine can open it.</template>
              <template v-if="setup.login.picks">After logging in, people pick a database.</template>
            </div>
          </template>
          <template v-else>
            <div class="text-body-2 font-weight-600 text-primary">No login</div>
            <div class="text-body-3 text-muted">
              <template v-if="setup.login.mode === 'fixed'">Runs as <code>{{ setup.login.account }}</code> from the config<template v-if="setup.login.picks">, and people pick a database</template>.</template>
              <template v-else>SQLite has no accounts.</template>
              Only this machine can open it.
            </div>
          </template>
        </div>
        <div class="width-1-3 width-100-sm padding-16">
          <div class="text-body-3 font-weight-600 text-muted margin-bottom-8">Tables</div>
          <div class="text-body-2 font-weight-600 text-primary">{{ plural(shown.length, 'shown', 'shown') }}</div>
          <div class="text-body-3 text-muted">{{ hidden.length }} hidden<template v-if="setup.views.length"> · {{ plural(setup.views.length, 'view', 'views') }}</template></div>
        </div>
      </div>

      <h2 class="text-body-1 font-weight-700 text-primary margin-bottom-8">In short</h2>
      <ul class="text-body-2 text-secondary margin-bottom-24" style="padding-left: 20px">
        <li v-for="line in summary" :key="line" class="margin-bottom-4">{{ line }}</li>
      </ul>

      <details class="bg-raised border border-subtle rounded-8 margin-bottom-24" data-types>
        <summary class="flex flex-items-center flex-gap-8 padding-x-16 padding-y-12 cursor-pointer">
          <span class="grow-1 text-body-2 font-weight-600 text-primary">How types are read</span>
          <span class="text-body-3 text-muted">{{ driverName[setup.database.driver] }}</span>
          <Icon name="down" :size="16" class="rotate-when-open shrink-0 text-muted" />
        </summary>
        <div class="border-top border-subtle padding-x-16 padding-y-8">
          <div class="flex flex-wrap flex-gutter-24">
            <div v-for="k in setup.types" :key="k.kind" class="width-50 width-100-sm border-bottom border-subtle padding-y-12">
              <div class="text-body-2 font-weight-700 text-primary margin-bottom-8">{{ kindWords[k.kind] || k.kind }}</div>
              <dl class="margin-0 text-body-3">
                <div class="flex flex-gap-12 padding-y-2">
                  <dt class="text-muted shrink-0" style="width: 80px">{{ driverName[setup.database.driver] }}</dt>
                  <dd class="margin-0 flex flex-wrap flex-gap-4 min-width-0">
                    <code v-for="ty in k.types" :key="ty" class="bg-sunken text-primary-1 rounded-4 padding-x-4">{{ ty }}</code>
                  </dd>
                </div>
                <div class="flex flex-gap-12 padding-y-2">
                  <dt class="text-muted shrink-0" style="width: 80px">Input</dt>
                  <dd class="margin-0 text-primary">{{ widgetWords[k.widget] || k.widget }}</dd>
                </div>
                <div class="flex flex-gap-12 padding-y-2">
                  <dt class="text-muted shrink-0" style="width: 80px">Filter</dt>
                  <dd class="margin-0 text-primary">{{ filterWords[k.filter] || k.filter }}</dd>
                </div>
              </dl>
            </div>
          </div>
          <p class="text-body-3 text-muted padding-y-12 margin-0">Any other type is read as {{ (kindWords[setup.types_fallback] || setup.types_fallback).toLowerCase() }}.</p>

          <div class="border-top border-subtle padding-y-12">
            <div class="text-body-2 font-weight-700 text-primary margin-bottom-8">From the database's rules</div>
            <ul class="ul-unstyled margin-0 text-body-3 text-secondary">
              <li class="padding-y-2">A foreign key makes a column a link: pick by name, filter by several.</li>
              <li class="padding-y-2">A column that can't be empty and has no default is required.</li>
              <li class="padding-y-2">A key the database numbers itself is read-only.</li>
            </ul>
          </div>

          <div class="border-top border-subtle padding-y-12">
            <div class="text-body-2 font-weight-700 text-blue-dark-1 margin-bottom-8">Worked out from names</div>
            <dl class="margin-0 text-body-3">
              <div v-for="[when, then, off] in nameRules" :key="when" class="flex flex-wrap flex-gap-x-12 padding-y-4 border-bottom border-subtle">
                <dt class="text-secondary" style="flex: 1 1 220px">{{ when }}</dt>
                <dd class="margin-0 text-primary" style="flex: 1 1 160px">{{ then }}</dd>
                <dd class="margin-0 text-muted" style="flex: 1 1 180px">Turn off: <code>{{ off }}</code></dd>
              </div>
            </dl>
          </div>
        </div>
      </details>

      <h2 class="text-body-1 font-weight-700 text-primary margin-bottom-4">Tables</h2>
      <p class="text-body-3 text-muted margin-bottom-12">
        Open one to see its columns. A value in <span class="text-green-dark-1 font-weight-600">green</span> is set in your config file, one in
        <span class="text-blue-dark-1 font-weight-600">blue</span> was worked out from the column's name (a created_at fills itself in); the rest comes from the database.
      </p>
      <details v-for="t in [...shown, ...hidden]" :key="t.name" class="bg-raised border border-subtle rounded-8 margin-bottom-8">
        <summary class="padding-x-16 padding-y-12 cursor-pointer">
          <div class="flex flex-items-center flex-gap-12">
            <span class="grow-1 min-width-0 text-body-2 font-weight-600 text-ellipsis" :class="t.hidden ? 'text-muted' : 'text-primary'">{{ t.label }}</span>
            <span class="shrink-0 text-nowrap text-body-3 text-muted">{{ plural(t.columns.length, 'column', 'columns') }}<template v-if="t.related.length"> · {{ t.related.length }} linked</template></span>
            <Icon name="down" :size="16" class="rotate-when-open shrink-0 text-muted" />
          </div>
          <div class="flex flex-items-center flex-gap-8 margin-top-4">
            <span v-if="t.hidden" class="grow-1 min-width-0 text-body-3 text-muted text-ellipsis">{{ { only_listed: 'Hidden: not listed in the config', guess: "Hidden: a framework's bookkeeping table" }[t.hidden_by] || 'Hidden by the config' }}</span>
            <span v-else class="grow-1 min-width-0 text-body-3 text-muted text-ellipsis">{{ columnPreview(t) }}</span>
            <ConfigMark v-if="marks(t).config" :text="marks(t).config + ' config'" class="shrink-0" />
            <ConfigMark v-if="marks(t).guessed" :text="marks(t).guessed + ' from names'" muted class="shrink-0" />
          </div>
        </summary>

        <div class="border-top border-subtle padding-16">
          <dl class="flex flex-wrap text-body-2 margin-0 margin-bottom-12">
            <dt class="width-25 width-100-sm text-muted padding-y-4">In the database</dt>
            <dd class="width-75 width-100-sm text-primary padding-y-4 margin-0 min-width-0"><code class="text-ellipsis block">{{ t.name }}</code></dd>
            <template v-if="!t.hidden">
              <template v-for="row in [
                ['Rights', permissionWords(t.permissions), 'permissions'],
                ['Sorted by', sortWords(t), 'sort'],
                ['List shows', t.list_columns.map((n) => columnLabel(t, n)).join(', '), 'list_columns'],
                ['Change many at once', t.bulk_edit.length ? t.bulk_edit.map((n) => columnLabel(t, n)).join(', ') : 'Not set up', 'bulk_edit'],
                ['Linked tabs', t.related.length ? t.related.map((r) => r.label).join(', ') : 'None', 'related'],
                ['Row key', t.primary_key || 'None: rows can be viewed and added, not changed', ''],
              ]" :key="row[0]">
                <dt class="width-25 width-100-sm text-muted padding-y-4">{{ row[0] }}</dt>
                <dd
                  class="width-75 width-100-sm padding-y-4 margin-0"
                  :class="sourceClass[row[2] && from(t, row[2]) ? 'config' : row[2] && t.guessed.includes(row[2]) ? 'name' : '']"
                  :title="row[2] && from(t, row[2]) ? sourceTitle.config : row[2] && t.guessed.includes(row[2]) ? sourceTitle.name : null"
                >{{ row[1] }}</dd>
              </template>
            </template>
          </dl>

          <div class="flex flex-wrap flex-gutter-12">
            <div v-for="c in t.columns" :key="c.name" class="width-1-3 width-50-md width-100-sm margin-bottom-12" data-setup-column>
              <div class="bg-surface rounded-8 padding-x-12 padding-y-8" style="height: 100%">
                <div class="text-body-2 font-weight-600 margin-bottom-4" :class="c.hidden ? 'text-muted' : from(c, 'label') ? 'text-green-dark-1' : 'text-primary'" :title="from(c, 'label') ? sourceTitle.config : null">{{ c.label }}</div>
                <dl class="margin-0 text-body-3">
                  <div class="flex flex-gap-8 padding-y-2">
                    <dt class="text-muted shrink-0" style="width: 96px">Column</dt>
                    <dd class="margin-0 min-width-0" data-mono>{{ c.name }}</dd>
                  </div>
                  <div v-for="[label, value, source] in columnLines(c)" :key="label" class="flex flex-gap-8 padding-y-2">
                    <dt class="text-muted shrink-0" style="width: 96px">{{ label }}</dt>
                    <dd class="margin-0 min-width-0" :class="sourceClass[source]" :title="sourceTitle[source]" :data-mono="label === 'Database type' ? '' : null" style="overflow-wrap: anywhere">{{ value }}</dd>
                  </div>
                </dl>
              </div>
            </div>
          </div>
        </div>
      </details>

      <template v-if="setup.views.length">
        <h2 class="text-body-1 font-weight-700 text-primary margin-top-24 margin-bottom-8">Views</h2>
        <div v-for="v in setup.views" :key="v.name" class="bg-raised border border-subtle rounded-8 padding-x-16 padding-y-12 margin-bottom-8">
          <div class="flex flex-items-center flex-gap-8">
            <span class="grow-1 min-width-0 text-body-2 font-weight-600 text-primary text-ellipsis">{{ v.label }}</span>
            <ConfigMark class="shrink-0" />
          </div>
          <p class="text-body-3 text-muted">One row per {{ v.group_by ? v.group_by.label.toLowerCase() + ' of ' + v.table : v.table }}, showing {{ v.columns.map((c) => c.label).join(', ') }}</p>
        </div>
      </template>

      <h2 class="text-body-1 font-weight-700 text-primary margin-top-24 margin-bottom-4">As a config file</h2>
      <p class="text-body-3 text-muted margin-bottom-12">Everything above, written out the way <code>config.yaml</code> takes it: copy it and edit, instead of starting from nothing. The database password and the users' password hashes are left out.</p>
      <details class="bg-raised border border-subtle rounded-8">
        <summary class="flex flex-items-center flex-gap-12 padding-x-16 padding-y-12 cursor-pointer">
          <Icon name="copy" :size="16" class="shrink-0" />
          <span class="grow-1 min-width-0 text-body-2 font-weight-600 text-primary text-ellipsis">Show the YAML</span>
          <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface padding-x-12 shrink-0" @click.prevent="copyYAML">Copy</button>
          <Icon name="down" :size="16" class="rotate-when-open shrink-0 text-muted" />
        </summary>
        <div class="border-top border-subtle padding-16">
          <pre data-mono class="bg-sunken rounded-4 padding-12 text-primary">{{ setup.yaml }}</pre>
        </div>
      </details>
    </template>
  </div>
</template>
