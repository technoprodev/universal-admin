<script setup>
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api.js'
import { download } from '../download.js'
import { state, toast, loadSchema } from '../state.js'
import { newTable, goodName } from '../structure.js'
import SidePanel from '../components/SidePanel.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import { optionLabel, rowsWords, bytesWords, driverName } from '../format.js'
import Icon from '../components/Icon.vue'
import CodeList from '../components/CodeList.vue'
import PageHeader from '../components/PageHeader.vue'

// How this admin is set up, in words, for reading only: the config file is
// the one place to change it. Three folded boxes (the facts, how types are
// read, the whole setup as YAML for whoever edits the file), then every table.
const setup = ref(null)
const error = ref('')
api.setup().then(
  (s) => (setup.value = s),
  (e) => (error.value = e.message),
)
// Each table's rows and size on disk, from the database.
const stats = ref({})
api.stats().then((r) => (stats.value = r.tables), () => {})
const sizeWords = (name) => [rowsWords(stats.value[name]), bytesWords(stats.value[name]?.bytes)].filter(Boolean).join(' · ')

// Every table and row, as SQL that makes the database again: a backup to
// load into an empty database of the same kind. There when the query page
// is, since it reads every column the same way.
const dumping = ref(false)
// A full backup with the database's own tool (pg_dump, mysqldump), when it's
// installed where Universal Admin runs, or a copy of a SQLite file.
const backingUp = ref(false)
async function fullBackup() {
  backingUp.value = true
  try {
    const name = setup.value?.database.name || 'database'
    await download(name + (setup.value?.database.backup === 'file' ? '.db' : '.sql'), () => api.backupFile())
  } catch (e) {
    toast(e.message, 'error')
  } finally {
    backingUp.value = false
  }
}
// Loading a .sql file (a Download as SQL file, or a plain script): it asks
// first, then runs the whole file as one, and every page shows the result.
const loadInput = ref(null)
const loading = ref(false)
const loadConfirm = ref(null)
async function loadFile(e) {
  const f = e.target.files?.[0]
  e.target.value = ''
  if (!f) return
  if (f.size > 60 * 1024 * 1024) return toast('That file is over 60 MB: load it with the database\'s own tools (psql, mysql, sqlcmd).', 'error')
  const size = f.size < 1024 * 1024 ? `${Math.max(1, Math.round(f.size / 1024))} KB` : `${(f.size / 1024 / 1024).toFixed(1)} MB`
  const ok = await loadConfirm.value.ask(`Load ${f.name}?`, `It runs every statement in it (${size}) on ${setup.value?.database.name || 'this database'}, with your account's rights. Files from Download as SQL load back as they were. Backups made by pg_dump or mysqldump need psql or mysql instead.`, 'Load it', false)
  if (!ok) return
  loading.value = true
  try {
    await api.load(await f.text())
    await loadSchema()
    setup.value = await api.setup()
    toast(`Loaded ${f.name}.`, 'done')
  } catch (err) {
    toast(err.message, 'error')
  } finally {
    loading.value = false
  }
}
async function downloadSQL() {
  dumping.value = true
  try {
    await download(`${setup.value?.database.name || 'database'}.sql`, () => api.sqlFile())
  } catch (e) {
    toast(e.message, 'error')
  } finally {
    dumping.value = false
  }
}

// A new table, where changes are allowed: a name, a key that counts up,
// and the timestamps the admin fills in; columns come on its structure page.
const router = useRouter()
const tablePanel = ref(null)
const newName = ref('')
const stamps = ref(true)
const newProblem = computed(() => goodName(newName.value) || (setup.value?.tables.some((t) => t.name === newName.value) ? 'There is a table with that name already.' : ''))
const newSQL = computed(() => newTable(setup.value?.database.driver || 'sqlite', newName.value || 'new_table', { timestamps: stamps.value }))
const creating = ref(false)
const createError = ref('')
const triedCreate = ref(false)
const newNameInput = ref(null)
const newShown = computed(() => !!newProblem.value && (triedCreate.value || !!newName.value))
async function createTable() {
  if (creating.value) return
  triedCreate.value = true
  if (newProblem.value) return newNameInput.value?.focus()
  creating.value = true
  createError.value = ''
  try {
    await api.query(newSQL.value, true)
    await loadSchema()
    tablePanel.value.close()
    router.push(`/t/${newName.value}/structure`)
  } catch (e) {
    createError.value = e.message
  } finally {
    creating.value = false
  }
}

// The database's own code: procedures and functions (and triggers, which
// also show on each table's structure page), to read.
const routines = ref(null) // null until read
api.routines().then((r) => (routines.value = r.routines || []), () => (routines.value = []))
const code = computed(() => (routines.value || []).filter((r) => r.kind !== 'trigger'))
const triggerCount = computed(() => (routines.value || []).filter((r) => r.kind === 'trigger').length)
// Triggers belong to a table: one row per table, with how many it has.
const triggerTables = computed(() => {
  const by = {}
  for (const r of routines.value || []) if (r.kind === 'trigger') by[r.table] = (by[r.table] || 0) + 1
  return Object.entries(by)
    .map(([name, n]) => ({ name, n, label: state.schema?.tables.find((x) => x.name === name)?.label || name }))
    .sort((a, b) => a.label.localeCompare(b.label))
})

const shown = computed(() => setup.value?.tables.filter((t) => !t.hidden) || [])
const hidden = computed(() => setup.value?.tables.filter((t) => t.hidden) || [])
const plural = (n, one, many) => `${n.toLocaleString()} ${n === 1 ? one : many}`
const columnCount = (t) => plural(t.columns.length, 'column', 'columns') + (t.related.length ? ` · ${t.related.length} linked` : '')

// The overview, in two groups: the database (what it is, where, and the
// account it's read with), and a checklist of what this admin does, each
// thing on or off. An off line names the setting that turns it on, so
// whoever can't find a feature knows what to ask for.
const overview = computed(() => {
  const s = setup.value
  if (!s) return { database: [], admin: [] }
  const d = s.database
  const names = (list) => list.map((t) => t.label).join(', ')
  const shownTables = s.tables.filter((t) => !t.hidden)
  const withSetting = (key) => shownTables.filter((t) => (Array.isArray(t[key]) ? t[key].length : t[key]))
  const admin = []
  const add = (on, text, hint = '') => admin.push({ on, text, hint })

  if (s.login.mode === 'accounts') add(true, 'People log in with their own database accounts')
  else if (s.login.mode === 'fixed') add(null, `No login: it opens as ${s.login.account}, on this computer only`, 'Leave the account out of connect for a login page')
  else add(null, 'No login (SQLite has no accounts), on this computer only')

  if (s.query === 'write') add(true, 'Query page, changing data too (asks before each change)')
  else if (s.query === 'read') {
    add(true, 'Query page, reading only')
    add(false, 'Changing data from the Query page', 'query: write')
  } else add(false, 'Query page', 'query: read')
  if (d.driver !== 'sqlite') s.processes ? add(true, 'Running queries, with Stop') : add(false, 'Running queries, with Stop', 'processes: true')

  const bulk = withSetting('bulk_edit')
  bulk.length ? add(true, `Change many rows at once: ${names(bulk)}`) : add(false, 'Change many rows at once', 'bulk_edit on a table')
  const imports = withSetting('import')
  imports.length ? add(true, `Import from CSV: ${names(imports)}`) : add(false, 'Import from CSV', 'import: true on a table')
  const empties = withSetting('empty')
  empties.length ? add(true, `Empty a table: ${names(empties)}`) : add(false, 'Empty a table', 'empty: true on a table')
  s.views.length ? add(true, `Views: ${s.views.map((v) => v.label).join(', ')}`) : add(false, 'Views across tables', 'views')

  if (hidden.value.length) add(null, `Hidden: ${names(hidden.value)}`)
  add(null, s.config_file ? `Config file: ${s.config_file}` : 'No config file: all of this is worked out from the database')

  return {
    database: [
      ['Engine', [driverName[d.driver], d.version].filter(Boolean).join(' ')],
      [d.driver === 'sqlite' ? 'File' : 'Server', d.server],
      ...(d.driver === 'sqlite' ? [] : [['Database', d.name]]),
      // Logged in, when people use their own accounts; a fixed account is
      // only what the admin connects with.
      ...(d.account ? [[s.login.mode === 'accounts' ? 'Logged in as' : 'Connected as', d.account]] : []),
    ],
    admin,
  }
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

const kindWords = {
  string: 'Text', text: 'Long text', int: 'Whole number', decimal: 'Number', bool: 'Yes or no', date: 'Date', datetime: 'Date and time',
  time: 'Time', enum: 'Choice', json: 'JSON', binary: 'File data', relation: 'Link',
}

// columnLines: what the admin makes of a column (its database facts are
// shown above these), one labelled line each,
// with where it came from: "config" (your file), "name" (worked out from
// the column's name) or "" (the database).
function columnLines(c) {
  const src = (setting) => (from(c, setting) ? 'config' : c.guessed.includes(setting) ? 'name' : '')
  const lines = []
  if (c.hidden) return [['Shown', 'Hidden', src('hidden')]]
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
// The kind any unlisted type becomes, for its input and filter.
const fallbackKind = computed(() => setup.value?.types.find((k) => k.kind === setup.value.types_fallback))

const nameRules = [
  ['A *_id column with no foreign key, when a table of that name exists', 'Links to it', 'type: int'],
  ['created_at, updated_at', 'Fill themselves in', 'auto: none'],
  ['A *_count column', 'Read-only', 'readonly: false'],
  ['Names that look secret (password, token, digest)', 'Hidden', 'hidden: false'],
  ['Framework tables (schema_migrations and the like)', 'Hidden', 'hidden: false'],
]
const sourceClass = { config: 'text-primary-1 font-weight-600', name: 'text-secondary font-style-italic', '': 'text-primary' }
const sourceTitle = { config: 'Set in your config file', name: 'Worked out from the name', '': 'From the database' }

const from = (item, setting) => item.config.includes(setting)

// A view's query, to run or change on the query page.
async function copySQL(v) {
  try {
    await navigator.clipboard.writeText(setup.value.view_sql[v.name])
    toast(`Copied the SQL of ${v.label}.`, 'done')
  } catch {
    toast("Your browser didn't allow copying. Open it and select the text instead.", 'error')
  }
}

async function copyYAML() {
  try {
    await navigator.clipboard.writeText(setup.value.yaml)
    toast('Copied. Paste it into config.yaml and restart to use it.', 'done')
  } catch {
    toast("Your browser didn't allow copying. Select the text below instead.", 'error')
  }
}

// What each button needs, and the note under them saying what's off and
// what turns it on: the config's query setting, or the database's own tool.
const canRead = computed(() => state.session?.query !== 'off')
const canWrite = computed(() => state.session?.query === 'write')
const backupNeeds = computed(() => ({ postgres: 'pg_dump', mysql: 'mysqldump' })[setup.value?.database.driver] || '')
const offNote = computed(() => {
  const notes = []
  if (!canRead.value) notes.push('To turn these on, set query: write in the config file (query: read is enough for Download as SQL).')
  else if (!canWrite.value) notes.push('To turn on New table and Load a .sql file, set query: write in the config file.')
  if (setup.value && !setup.value.database.backup && backupNeeds.value) notes.push(`To turn on Full backup, install ${backupNeeds.value} on this computer, as new as the database server.`)
  return notes.join(' ')
})
</script>

<template>
  <div>
    <PageHeader title="Setup">
      How this admin is set up, from your config file and your database. To change it, edit <code>config.yaml</code> and restart.
      <template #actions>
        <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface font-weight-600 flex flex-items-center flex-gap-4 padding-x-12" :disabled="!canWrite || loading" title="Run a .sql file, such as one from Download as SQL" @click="loadInput.click()">
          <Icon name="upload" :size="14" /> {{ loading ? 'Loading...' : 'Load a .sql file' }}
        </button>
        <input ref="loadInput" type="file" accept=".sql,.txt,text/plain,application/sql" hidden @change="loadFile">
        <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface font-weight-600 flex flex-items-center flex-gap-4 padding-x-12" :disabled="!canWrite" @click="newName = ''; createError = ''; triedCreate = false; tablePanel.open()">
          <Icon name="plus" :size="14" /> New table
        </button>
        <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface font-weight-600 flex flex-items-center flex-gap-4 padding-x-12" :disabled="!canRead || dumping" title="Every table and row, as SQL that makes the database again" @click="downloadSQL">
          <Icon name="download" :size="14" /> {{ dumping ? 'Preparing...' : 'Download as SQL' }}
        </button>
        <button v-if="setup?.database.backup || backupNeeds" type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface font-weight-600 flex flex-items-center flex-gap-4 padding-x-12" :disabled="!setup.database.backup || backingUp" :title="setup.database.backup === 'file' ? 'A copy of the whole database file' : 'Everything, made by ' + setup.database.backup + ' on this server'" @click="fullBackup">
          <Icon name="download" :size="14" /> {{ backingUp ? 'Backing up...' : setup.database.backup === 'file' ? 'Download the file' : 'Full backup (' + (setup.database.backup || backupNeeds) + ')' }}
        </button>
        <p v-if="offNote" class="text-body-3 text-muted" style="flex-basis: 100%">{{ offNote }}</p>
      </template>
    </PageHeader>

    <div v-if="error" class="bg-red-light-1 text-red-dark-1 border border-subtle rounded-8 padding-x-16 padding-y-12 text-body-2">{{ error }}</div>
    <div v-else-if="!setup" aria-busy="true" inert>
      <div v-for="label in ['Overview', 'How types are read', 'Show the YAML']" :key="label" class="flex flex-items-center bg-raised border border-subtle rounded-8 padding-x-16 padding-y-12 margin-bottom-8 text-body-2 font-weight-600 text-primary">{{ label }}</div>
      <h2 class="text-body-1 font-weight-700 text-primary margin-top-24 margin-bottom-12">Tables</h2>
      <div class="skeleton bg-raised border border-subtle rounded-8">
        <div v-for="i in 6" :key="i" class="padding-x-16 padding-y-12" :class="{ 'border-top border-subtle': i > 1 }">
          <div class="text-body-2 font-weight-600 margin-bottom-4"><span>A table name</span></div>
          <div class="text-body-2"><span>Some columns, and a few more</span></div>
        </div>
      </div>
    </div>

    <template v-else>
      <details class="bg-raised border border-subtle rounded-8 margin-bottom-8" data-facts>
        <summary class="flex flex-items-center flex-gap-8 padding-x-16 padding-y-12 cursor-pointer">
          <span class="grow-1 text-body-2 font-weight-600 text-primary">Overview</span>
          <span class="text-body-2 text-muted text-ellipsis min-width-0">{{ driverName[setup.database.driver] }} · {{ setup.database.name }}</span>
          <Icon name="down" :size="16" class="rotate-when-open shrink-0 text-muted" />
        </summary>
        <div class="flex flex-wrap border-top border-subtle">
          <div class="width-40 width-100-sm padding-16">
            <div class="text-body-2 font-weight-700 text-primary margin-bottom-8">Database</div>
            <dl class="text-body-2 margin-0">
              <div v-for="[label, value] in overview.database" :key="label" class="flex flex-gap-12 padding-y-2">
                <dt class="text-muted shrink-0" style="width: 104px">{{ label }}</dt>
                <dd class="margin-0 text-primary min-width-0" style="overflow-wrap: anywhere">{{ value }}</dd>
              </div>
            </dl>
          </div>
          <!-- What this admin does, on or off; an off line says what turns it on. -->
          <div class="width-60 width-100-sm padding-16">
            <div class="text-body-2 font-weight-700 text-primary margin-bottom-8">This admin</div>
            <ul class="text-body-2 margin-0 padding-0 ul-unstyled" data-checklist>
              <li v-for="item in overview.admin" :key="item.text" class="flex flex-gap-8 padding-y-2" :data-on="item.on === null ? null : String(item.on)">
                <span class="inline-flex shrink-0 padding-top-2" :class="item.on ? 'text-primary-1' : 'text-muted'" :aria-label="item.on ? 'On' : item.on === false ? 'Off' : null">
                  <Icon :name="item.on ? 'check' : item.on === false ? 'close' : 'info'" :size="16" />
                </span>
                <span class="min-width-0" :class="item.on === false ? 'text-secondary' : 'text-primary'" style="overflow-wrap: anywhere">
                  {{ item.text }}<template v-if="item.on === false">: off</template>
                  <span v-if="item.hint" class="block text-body-3 text-muted"><template v-if="item.on === false">To turn it on: </template><code>{{ item.hint }}</code></span>
                </span>
              </li>
            </ul>
          </div>
        </div>
      </details>

      <details class="bg-raised border border-subtle rounded-8 margin-bottom-8" data-types>
        <summary class="flex flex-items-center flex-gap-8 padding-x-16 padding-y-12 cursor-pointer">
          <span class="grow-1 text-body-2 font-weight-600 text-primary">How types are read</span>
          <Icon name="down" :size="16" class="rotate-when-open shrink-0 text-muted" />
        </summary>
        <div class="border-top border-subtle padding-x-16 padding-y-8">
          <div class="flex flex-wrap flex-gutter-24">
            <div v-for="k in setup.types" :key="k.kind" class="width-50 width-100-sm border-bottom border-subtle padding-y-12">
              <div class="text-body-2 font-weight-700 text-primary margin-bottom-8">{{ kindWords[k.kind] || k.kind }}</div>
              <dl class="margin-0 text-body-2">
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
            <!-- Whatever isn't listed: read as the fallback kind, with its input and filter. -->
            <div class="width-50 width-100-sm border-bottom border-subtle padding-y-12">
              <div class="text-body-2 font-weight-700 text-primary margin-bottom-8">Any other type</div>
              <dl class="margin-0 text-body-2">
                <div class="flex flex-gap-12 padding-y-2">
                  <dt class="text-muted shrink-0" style="width: 80px">Read as</dt>
                  <dd class="margin-0 text-primary">{{ kindWords[setup.types_fallback] || setup.types_fallback }}</dd>
                </div>
                <div class="flex flex-gap-12 padding-y-2">
                  <dt class="text-muted shrink-0" style="width: 80px">Input</dt>
                  <dd class="margin-0 text-primary">{{ widgetWords[fallbackKind?.widget] || fallbackKind?.widget }}</dd>
                </div>
                <div class="flex flex-gap-12 padding-y-2">
                  <dt class="text-muted shrink-0" style="width: 80px">Filter</dt>
                  <dd class="margin-0 text-primary">{{ filterWords[fallbackKind?.filter] || fallbackKind?.filter }}</dd>
                </div>
              </dl>
            </div>
          </div>

          <!-- Up 1px: its top line sits on the cards' bottom line instead of doubling it. -->
          <div class="border-top border-subtle padding-y-12" style="margin-top: -1px">
            <div class="text-body-2 font-weight-700 text-primary margin-bottom-8">From the database's rules</div>
            <ul class="ul-unstyled margin-0 text-body-2 text-secondary">
              <li class="padding-y-2">A foreign key makes a column a link: pick by name, filter by several.</li>
              <li class="padding-y-2">A column that can't be empty and has no default is required.</li>
              <li class="padding-y-2">A key the database numbers itself is read-only.</li>
            </ul>
          </div>

          <div class="border-top border-subtle padding-y-12">
            <div class="text-body-2 font-weight-700 text-primary margin-bottom-8">Worked out from names</div>
            <ul class="ul-unstyled margin-0 text-body-2">
              <li v-for="[when, then, off] in nameRules" :key="when" class="padding-y-4">
                <span class="text-secondary">{{ when }}:</span> <span class="text-primary font-weight-600">{{ then.toLowerCase() }}</span>
                <span class="block text-body-3 text-muted">Undo with <code>{{ off }}</code></span>
              </li>
            </ul>
          </div>
        </div>
      </details>

      <details class="bg-raised border border-subtle rounded-8 margin-bottom-24">
        <summary class="flex flex-items-center flex-gap-12 padding-x-16 padding-y-12 cursor-pointer">
          <span class="grow-1 min-width-0 text-body-2 font-weight-600 text-primary text-ellipsis">Show the YAML</span>
          <button type="button" class="a text-body-2 font-weight-600 shrink-0" @click.prevent="copyYAML">Copy</button>
          <Icon name="down" :size="16" class="rotate-when-open shrink-0 text-muted" />
        </summary>
        <div class="border-top border-subtle padding-16">
          <p class="text-body-2 text-muted margin-bottom-12">This whole setup, written out the way <code>config.yaml</code> takes it: copy it and edit, instead of starting from nothing. The database password and the users' password hashes are left out.</p>
          <pre data-mono class="bg-sunken rounded-4 padding-12 text-primary">{{ setup.yaml }}</pre>
        </div>
      </details>

      <h2 class="text-body-1 font-weight-700 text-primary margin-bottom-4">Tables</h2>
      <p class="text-body-2 text-muted margin-bottom-12">
        Open one to see its columns. A value in <span class="text-primary-1 font-weight-600">blue</span> is set in your config file, one in
        <span class="text-secondary font-style-italic">italics</span> was worked out from the column's name (a created_at fills itself in); the rest comes from the database.
      </p>
      <div class="bg-raised border border-subtle rounded-8 overflow-hidden">
        <details v-for="(t, i) in [...shown, ...hidden]" :key="t.name" :class="{ 'border-top border-subtle': i }">
          <summary class="padding-x-16 padding-y-12 cursor-pointer">
            <div class="flex flex-items-center flex-gap-12">
              <span class="grow-1 min-width-0 text-body-2 font-weight-600 text-ellipsis" :class="t.hidden ? 'text-muted' : 'text-primary'">{{ t.label }}</span>
              <span class="shrink-0 text-nowrap text-body-2 text-muted hidden-sm">{{ columnCount(t) }}</span>
              <Icon name="down" :size="16" class="rotate-when-open shrink-0 text-muted" />
            </div>
            <div class="flex flex-items-center flex-gap-8 margin-top-4">
              <span v-if="t.hidden" class="grow-1 min-width-0 text-body-2 text-muted text-ellipsis">{{ { only_listed: 'Hidden: not listed in the config', guess: "Hidden: a framework's bookkeeping table" }[t.hidden_by] || 'Hidden by the config' }}</span>
              <span v-else class="grow-1 min-width-0 text-body-2 text-muted text-ellipsis">{{ columnPreview(t) }}</span>
            </div>
          </summary>

          <div class="border-top border-subtle margin-x-16 padding-y-16">
            <div class="text-body-2 font-weight-700 text-primary margin-bottom-4">Database</div>
            <dl class="flex flex-wrap text-body-2 margin-0 margin-bottom-12">
              <dt class="width-25 width-40-sm text-muted padding-y-4 padding-right-12">Table</dt>
              <dd class="width-75 width-60-sm text-primary padding-y-4 margin-0 min-width-0"><code class="block" style="overflow-wrap: anywhere">{{ t.name }}</code></dd>
              <!-- On a phone the count lives here; on a wide screen it's on the closed row. -->
              <dt class="width-25 width-40-sm text-muted padding-y-4 padding-right-12 hidden-sm-greater">Columns</dt>
              <dd class="width-75 width-60-sm text-primary padding-y-4 margin-0 hidden-sm-greater">{{ columnCount(t) }}</dd>
              <template v-if="t.comment">
                <dt class="width-25 width-40-sm text-muted padding-y-4 padding-right-12">Note</dt>
                <dd class="width-75 width-60-sm text-primary padding-y-4 margin-0">{{ t.comment }}</dd>
              </template>
              <template v-if="sizeWords(t.name)">
                <dt class="width-25 width-40-sm text-muted padding-y-4 padding-right-12">Size</dt>
                <dd class="width-75 width-60-sm text-primary padding-y-4 margin-0">{{ sizeWords(t.name) }}</dd>
              </template>
              <dt class="width-25 width-40-sm text-muted padding-y-4 padding-right-12">Row key</dt>
              <dd class="width-75 width-60-sm text-primary padding-y-4 margin-0">{{ t.key_from === 'unique' ? `${t.primary_key}: no primary key, so this unique column tells rows apart` : t.primary_key || 'None: rows can be viewed and added, not changed' }}</dd>
              <template v-if="t.indexes.length">
                <dt class="width-25 width-40-sm text-muted padding-y-4 padding-right-12">Indexes</dt>
                <dd class="width-75 width-60-sm min-width-0 padding-y-4 margin-0">
                  <!-- A long index name breaks onto the next line on a phone,
                       as every other value here does, instead of running off. -->
                  <div v-for="ix in t.indexes" :key="ix.name" class="flex flex-wrap flex-gap-x-8 text-primary margin-bottom-4" style="overflow-wrap: anywhere">
                    <span class="min-width-0">{{ ix.columns.join(', ') }}</span>
                    <span class="text-muted">{{ [ix.primary ? 'primary key' : ix.unique ? 'unique' : '', ix.partial ? 'some rows only' : ''].filter(Boolean).join(', ') }}</span>
                    <code class="text-muted min-width-0">{{ ix.name }}</code>
                  </div>
                </dd>
              </template>
            </dl>
            <template v-if="!t.hidden">
              <div class="text-body-2 font-weight-700 text-primary margin-bottom-4">This admin</div>
              <dl class="flex flex-wrap text-body-2 margin-0 margin-bottom-12">
                <template v-for="row in [
                  ['Rights', permissionWords(t.permissions), 'permissions'],
                  ['Sorted by', sortWords(t), 'sort'],
                  ['List shows', t.list_columns.map((n) => columnLabel(t, n)).join(', '), 'list_columns'],
                  ['Change many at once', t.bulk_edit.length ? t.bulk_edit.map((n) => columnLabel(t, n)).join(', ') : 'Not set up', 'bulk_edit'],
                  ['Linked tabs', t.related.length ? t.related.map((r) => r.label).join(', ') : 'None', 'related'],
                  ['Import from CSV', t.import ? 'Allowed' : 'Off', 'import'],
                  ['Empty the table', t.empty ? 'Allowed' : 'Off', 'empty'],
                ]" :key="row[0]">
                  <dt class="width-25 width-40-sm text-muted padding-y-4 padding-right-12">{{ row[0] }}</dt>
                  <dd
                    class="width-75 width-60-sm padding-y-4 margin-0"
                    :class="sourceClass[from(t, row[2]) ? 'config' : t.guessed.includes(row[2]) ? 'name' : '']"
                    :title="from(t, row[2]) ? sourceTitle.config : t.guessed.includes(row[2]) ? sourceTitle.name : null"
                  >{{ row[1] }}</dd>
                </template>
              </dl>
            </template>
            <div class="text-body-2 font-weight-700 text-primary margin-bottom-8">Columns</div>

            <div class="flex flex-wrap flex-gutter-12">
              <div v-for="c in t.columns" :key="c.name" class="width-1-3 width-50-md width-100-sm margin-bottom-12" data-setup-column>
                <div class="bg-surface rounded-8 padding-x-12 padding-y-8 height-100">
                  <div class="text-body-2 font-weight-600 margin-bottom-4" :class="c.hidden ? 'text-muted' : from(c, 'label') ? 'text-primary-1' : 'text-primary'" :title="from(c, 'label') ? sourceTitle.config : null">{{ c.label }}</div>
                  <dl class="margin-0 text-body-2">
                    <div class="flex flex-gap-8 padding-y-2">
                      <dt class="text-muted shrink-0" style="width: 112px">Column</dt>
                      <dd class="margin-0 min-width-0" data-mono>{{ c.name }}</dd>
                    </div>
                    <div class="flex flex-gap-8 padding-y-2">
                      <dt class="text-muted shrink-0" style="width: 112px">Database type</dt>
                      <dd class="margin-0 min-width-0" data-mono style="overflow-wrap: anywhere">{{ c.db_type }}</dd>
                    </div>
                    <div v-if="c.comment" class="flex flex-gap-8 padding-y-2">
                      <dt class="text-muted shrink-0" style="width: 112px">Note</dt>
                      <dd class="margin-0 min-width-0 text-primary" style="overflow-wrap: anywhere">{{ c.comment }}</dd>
                    </div>
                    <div class="border-top border-subtle margin-y-4"></div>
                    <div v-for="[label, value, source] in columnLines(c)" :key="label" class="flex flex-gap-8 padding-y-2">
                      <dt class="text-muted shrink-0" style="width: 112px">{{ label }}</dt>
                      <dd class="margin-0 min-width-0" :class="sourceClass[source]" :title="sourceTitle[source]" style="overflow-wrap: anywhere">{{ value }}</dd>
                    </div>
                  </dl>
                </div>
              </div>
            </div>
          </div>
        </details>
      </div>

      <template v-if="setup.views.length">
        <h2 class="text-body-1 font-weight-700 text-primary margin-top-24 margin-bottom-8">Views</h2>
        <div v-for="v in setup.views" :key="v.name" class="bg-raised border border-subtle rounded-8 padding-16 margin-bottom-8">
          <div class="text-body-2 font-weight-600 text-primary margin-bottom-4">{{ v.label }}</div>
          <p class="text-body-2 text-muted">One row per {{ v.group_by ? v.group_by.label.toLowerCase() + ' of ' + v.table : v.table }}, showing {{ v.columns.map((c) => c.label).join(', ') }}</p>
          <details v-if="setup.view_sql?.[v.name]" class="margin-top-12">
            <summary class="flex flex-items-center flex-gap-4 cursor-pointer text-body-3 font-weight-600 text-primary-1">
              Show the SQL <Icon name="down" :size="14" class="rotate-when-open" />
              <button type="button" class="a text-body-3 font-weight-600 margin-left-auto" @click.prevent="copySQL(v)">Copy</button>
            </summary>
            <div class="padding-top-12"><pre data-mono class="bg-sunken rounded-4 padding-16 text-primary">{{ setup.view_sql[v.name] }}</pre></div>
          </details>
        </div>
      </template>
    </template>
    <details v-if="routines" class="bg-raised border border-subtle rounded-8 margin-top-24">
      <summary class="flex flex-items-center flex-gap-8 padding-x-16 padding-y-12 cursor-pointer">
        <span class="grow-1 text-body-2 font-weight-600 text-primary">Procedures, functions and triggers</span>
        <span class="text-body-3 text-muted">{{ code.length + triggerCount }}</span>
        <Icon name="down" :size="16" class="rotate-when-open text-muted" />
      </summary>
      <div class="border-top border-subtle">
        <CodeList :items="code" />
        <p v-if="!code.length && !triggerCount" class="text-body-3 text-muted padding-x-16 padding-y-12">None yet. One made with SQL on the query page shows here, to read; the ones that come with extensions are left out.</p>
        <template v-if="triggerCount">
          <p class="text-body-3 font-weight-600 text-secondary padding-x-16 padding-top-12 padding-bottom-4" :class="{ 'border-top border-subtle': code.length }">Triggers, by table</p>
          <router-link v-for="g in triggerTables" :key="g.name" :to="`/t/${g.name}/structure`" class="a a-color-reset flex flex-items-center flex-gap-8 padding-x-16 padding-y-12 text-body-2 hover-bg-surface">
            <span class="grow-1 min-width-0 text-primary text-ellipsis">{{ g.label }}</span>
            <span class="shrink-0 text-body-3 text-muted">{{ g.n }} {{ g.n === 1 ? 'trigger' : 'triggers' }}</span>
            <Icon name="right" :size="16" class="shrink-0 text-muted" />
          </router-link>
        </template>
      </div>
    </details>

    <ConfirmDialog ref="loadConfirm" />
    <SidePanel ref="tablePanel" title="New table" @submit="createTable">
      <div>
        <label class="block"><span class="block text-body-3 font-weight-600 text-primary margin-bottom-4">Name</span><input ref="newNameInput" v-model="newName" class="field" autocapitalize="off" spellcheck="false" placeholder="e.g. delivery_notes" :aria-invalid="newShown ? 'true' : null" autofocus></label>
        <span v-if="newShown" class="error-message block margin-top-4">{{ newProblem }}</span>
      </div>
      <label class="flex flex-items-center flex-gap-8 text-body-2 text-primary"><input v-model="stamps" type="checkbox"> With created_at and updated_at</label>
      <p class="text-body-3 text-muted">It starts with a key that counts up by itself. Add its columns on the next page.</p>
      <div>
        <span class="block text-body-3 font-weight-600 text-primary margin-bottom-4">This runs</span>
        <pre class="bg-surface border border-subtle rounded-8 padding-12 text-body-3" style="white-space: pre-wrap; overflow-wrap: anywhere">{{ newSQL }}</pre>
      </div>
      <p v-if="createError" class="error-message">{{ createError }}</p>
      <template #actions>
        <button type="button" class="button grow-1 bg-raised border-subtle text-primary hover-bg-surface" @click="tablePanel.close()">Cancel</button>
        <button type="submit" class="button grow-1 bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600" :disabled="creating">{{ creating ? 'Making it...' : 'Make the table' }}</button>
      </template>
    </SidePanel>
  </div>
</template>
