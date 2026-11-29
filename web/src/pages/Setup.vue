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
        (guessedLinks.length ? `: ${(links.length - guessedLinks.length).toLocaleString()} by the database's own keys, ${guessedLinks.length.toLocaleString()} guessed from the column name.` : ', all by the database’s own keys.'),
    )
  }
  if (stamps.length) out.push(`${plural(stamps.length, 'timestamp', 'timestamps')} (created_at, updated_at) ${stamps.length === 1 ? 'fills itself' : 'fill themselves'} in on save.`)
  if (counters.length) out.push(`${plural(counters.length, 'counter is', 'counters are')} read-only, since the app keeps them.`)
  if (secrets.length) out.push(`${plural(secrets.length, 'column that looks', 'columns that look')} secret ${secrets.length === 1 ? 'is' : 'are'} hidden.`)
  out.push({ read: 'The query page is read-only.', write: 'The query page may change data, after asking, where the account is allowed to.', off: 'There is no query page.' }[s.query])
  out.push(fromConfig ? `Your config file sets ${plural(fromConfig, 'thing', 'things')}; everything else was found in the database or guessed.` : 'Your config file changes nothing yet: everything here was found in the database or guessed.')
  return out
})

const widgetWords = {
  text: 'Text', textarea: 'Long text', number: 'Number', toggle: 'Switch', date: 'Date', datetime: 'Date and time',
  time: 'Time', select: 'Dropdown', relation: 'Search and pick', json: 'JSON text', none: 'Not editable',
}
const filterWords = { contains: 'Contains text', range: 'From–to', in: 'Pick several', equals: 'Is exactly', none: 'No filter' }
const guessWords = { hidden: 'looks secret', relation: 'link from the name', readonly: 'a counter', auto: 'fills itself' }

function permissionWords(p) {
  const can = [p.create && 'add', p.read && 'view', p.update && 'change', p.delete && 'delete'].filter(Boolean)
  const cannot = [!p.create && 'add', !p.update && 'change', !p.delete && 'delete'].filter(Boolean)
  return 'Can ' + (can.length ? can.join(', ') : 'nothing') + (cannot.length ? `. Can't ${cannot.join(', ')}.` : '.')
}

function columnLabel(t, name) {
  return t.columns.find((c) => c.name === name)?.label || name
}

function sortWords(t) {
  if (!t.sort.column) return 'Database order'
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

function notes(c) {
  const out = []
  if (c.auto) out.push(c.auto === 'created' ? 'Filled in on create' : 'Filled in on every save')
  if (c.relation) out.push(`Link to ${c.relation.table}, shows ${c.relation.display}`)
  if (c.options?.length) out.push('Choices: ' + c.options.map((o) => optionLabel(c, o.value)).join(', '))
  if (c.required) out.push('Required')
  if (c.readonly && !c.auto) out.push('Read-only')
  return out
}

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

      <h2 class="text-body-1 font-weight-700 text-primary margin-bottom-4">Tables</h2>
      <p class="text-body-3 text-muted margin-bottom-12">
        Open one to see its columns. Inside,
        <ConfigMark />
        marks what your config file set, and
        <ConfigMark text="guessed" muted />
        what was guessed from column names, such as a created_at that fills itself in.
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
            <ConfigMark v-if="marks(t).guessed" :text="marks(t).guessed + ' guessed'" muted class="shrink-0" />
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
                <dd class="width-75 width-100-sm text-primary padding-y-4 margin-0">
                  {{ row[1] }}
                  <ConfigMark v-if="row[2] && from(t, row[2])" class="margin-left-4" />
                  <ConfigMark v-else-if="row[2] && t.guessed.includes(row[2])" text="guessed" muted class="margin-left-4" />
                </dd>
              </template>
            </template>
          </dl>

          <div class="overflow-x-auto" tabindex="0" role="region" :aria-label="t.label + ' columns'">
            <table class="table table-compact text-body-2" style="min-width: 640px">
              <thead>
                <tr>
                  <th class="text-left text-body-3 font-weight-500 text-muted">Column</th>
                  <th class="text-left text-body-3 font-weight-500 text-muted">Type</th>
                  <th class="text-left text-body-3 font-weight-500 text-muted">Input</th>
                  <th class="text-left text-body-3 font-weight-500 text-muted">Filter</th>
                  <th class="text-left text-body-3 font-weight-500 text-muted">Notes</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="c in t.columns" :key="c.name" :class="c.hidden ? 'text-muted' : 'text-secondary'">
                  <td>
                    <div class="font-weight-500" :class="c.hidden ? 'text-muted' : 'text-primary'">
                      {{ c.label }}
                      <ConfigMark v-if="from(c, 'label')" />
                    </div>
                    <code class="text-muted">{{ c.name }}</code>
                  </td>
                  <td>
                    {{ c.type }}
                    <ConfigMark v-if="from(c, 'type')" />
                    <div><code class="text-muted">{{ c.db_type }}</code></div>
                  </td>
                  <td>
                    {{ c.hidden ? 'Hidden' : widgetWords[c.widget] || c.widget }}
                    <ConfigMark v-if="from(c, 'hidden') || from(c, 'widget')" />
                  </td>
                  <td>
                    {{ c.hidden ? '—' : filterWords[c.filter] || c.filter }}
                    <ConfigMark v-if="from(c, 'filter')" />
                  </td>
                  <td>
                    <div v-for="n in notes(c)" :key="n">{{ n }}</div>
                    <ConfigMark v-for="s in c.config.filter((s) => ['relation', 'options', 'required', 'readonly', 'auto'].includes(s))" :key="s" :text="s + ': config'" class="margin-right-4" />
                    <ConfigMark v-for="g in c.guessed" :key="'g' + g" :text="'guessed: ' + (guessWords[g] || g)" muted class="margin-right-4" />
                  </td>
                </tr>
              </tbody>
            </table>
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
