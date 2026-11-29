<script setup>
import { computed, ref } from 'vue'
import { api } from '../api.js'
import { toast } from '../state.js'
import { optionLabel } from '../format.js'
import Icon from '../components/Icon.vue'
import ConfigMark from '../components/ConfigMark.vue'

// How this admin is set up, in words, for reading only: the config file is
// the one place to change it. Settings the file set carry a "config" mark;
// the rest were found in the database or are defaults.
const setup = ref(null)
const error = ref('')
api.setup().then(
  (s) => (setup.value = s),
  (e) => (error.value = e.message),
)

const shown = computed(() => setup.value?.tables.filter((t) => !t.hidden) || [])
const hidden = computed(() => setup.value?.tables.filter((t) => t.hidden) || [])
const driverName = { sqlite: 'SQLite', mysql: 'MySQL', postgres: 'PostgreSQL' }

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
  if (!t.sort.column) return 'Database order'
  return `${columnLabel(t, t.sort.column)}, ${t.sort.desc ? 'descending' : 'ascending'}`
}

const guessWords = { hidden: 'looks like a secret', relation: 'link from the name', readonly: 'a counter', auto: 'fills itself' }

function notes(c) {
  const out = []
  if (c.auto) out.push(c.auto === 'created' ? 'Filled in on create' : 'Filled in on every save')
  if (c.relation) out.push(`Link to ${c.relation.table}, shows ${c.relation.display}`)
  if (c.options?.length) out.push('Choices: ' + c.options.map((o) => optionLabel(c, o.value)).join(', '))
  if (c.required) out.push('Required')
  if (c.readonly) out.push('Read-only')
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
  <div class="container-960" style="margin-left: 0">
    <h1 class="h5 font-weight-700 text-primary">Setup</h1>
    <p class="text-body-3 text-muted margin-bottom-16">
      How this admin is set up. To change it, edit <code>config.yaml</code> and restart. Settings marked
      <ConfigMark />
      come from that file, and
      <ConfigMark text="guessed" muted />
      were guessed from names (a password_digest is hidden, created_at fills itself); the rest were found in the database or are defaults.
    </p>

    <div v-if="error" class="bg-red-light-1 text-red-dark-1 border border-subtle rounded-8 padding-x-16 padding-y-12 text-body-2">{{ error }}</div>
    <p v-else-if="!setup" class="text-body-2 text-muted">Loading...</p>

    <template v-else>
      <div class="flex flex-wrap bg-raised border border-subtle rounded-8 margin-bottom-16">
        <div class="width-25 width-50-sm padding-16">
          <div class="text-body-3 text-muted margin-bottom-4">Database</div>
          <div class="text-body-2 font-weight-600 text-primary">{{ driverName[setup.database.driver] }}</div>
          <code class="text-muted">{{ setup.database.name }}</code>
        </div>
        <div class="width-25 width-50-sm padding-16">
          <div class="text-body-3 text-muted margin-bottom-4">Login</div>
          <div class="text-body-2 font-weight-600 text-primary">{{ setup.users ? `${setup.users} ${setup.users === 1 ? 'user' : 'users'}` : 'No login' }}</div>
          <div class="text-body-3 text-muted">{{ setup.users ? 'Listed in the config' : 'Only this machine can open it' }}</div>
        </div>
        <div class="width-25 width-50-sm padding-16">
          <div class="text-body-3 text-muted margin-bottom-4">Tables</div>
          <div class="text-body-2 font-weight-600 text-primary">{{ shown.length }} shown</div>
          <div class="text-body-3 text-muted">{{ hidden.length }} hidden{{ setup.only_listed ? ', only listed ones show' : '' }}</div>
        </div>
        <div class="width-25 width-50-sm padding-16">
          <div class="text-body-3 text-muted margin-bottom-4">Views</div>
          <div class="text-body-2 font-weight-600 text-primary">{{ setup.views.length }}</div>
          <div class="text-body-3 text-muted">Lists across tables</div>
        </div>
      </div>

      <details class="bg-raised border border-subtle rounded-8 margin-bottom-24">
        <summary class="flex flex-items-center flex-gap-12 padding-x-16 padding-y-12 cursor-pointer">
          <Icon name="copy" :size="16" />
          <span class="grow-1 text-body-2 font-weight-600 text-primary">The whole setup as a config file</span>
          <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface padding-x-12" @click.prevent="copyYAML">Copy as YAML</button>
        </summary>
        <div class="border-top border-subtle padding-16">
          <p class="text-body-3 text-muted margin-bottom-8">Everything in effect, written out: edit it instead of starting from nothing. The database password and the users' password hashes are left out.</p>
          <pre data-mono class="bg-sunken rounded-4 padding-12 text-primary">{{ setup.yaml }}</pre>
        </div>
      </details>

      <h2 class="text-body-1 font-weight-700 text-primary margin-bottom-8">Tables</h2>
      <details v-for="t in [...shown, ...hidden]" :key="t.name" class="bg-raised border border-subtle rounded-8 margin-bottom-8">
        <summary class="flex flex-items-center flex-wrap flex-gap-8 padding-x-16 padding-y-12 cursor-pointer">
          <span class="text-body-2 font-weight-600" :class="t.hidden ? 'text-muted' : 'text-primary'">{{ t.label }}</span>
          <code class="text-muted">{{ t.name }}</code>
          <span v-if="t.hidden" class="inline-flex flex-items-center height-24px padding-x-8 rounded-4 text-body-3 bg-sunken text-secondary">{{ { only_listed: 'Hidden: not listed', guess: "Hidden: a framework's bookkeeping" }[t.hidden_by] || 'Hidden by config' }}</span>
          <span class="grow-1"></span>
          <span class="text-body-3 text-muted">{{ t.columns.length }} columns<template v-if="t.related.length"> · {{ t.related.length }} linked</template></span>
        </summary>

        <div class="border-top border-subtle padding-16">
          <dl v-if="!t.hidden" class="flex flex-wrap text-body-2 margin-bottom-12">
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
              </dd>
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
            <span class="text-body-2 font-weight-600 text-primary">{{ v.label }}</span>
            <code class="text-muted">{{ v.name }}</code>
            <ConfigMark />
          </div>
          <p class="text-body-3 text-muted">
            One row per <strong class="text-secondary">{{ v.base }}</strong>, showing {{ v.columns.map((c) => c.label).join(', ') }}
          </p>
        </div>
      </template>
    </template>
  </div>
</template>
