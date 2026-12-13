<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api.js'
import { state, toast, loadSchema } from '../state.js'
import { backTo } from '../back.js'
import * as sql from '../structure.js'
import Icon from '../components/Icon.vue'
import PageHeader from '../components/PageHeader.vue'
import SidePanel from '../components/SidePanel.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'

// A table's structure: its columns and indexes, and forms to add, rename or
// delete them, or the table itself. Each change is written as SQL in the
// database's own words, shown, then run the way the query page runs a
// change, so it needs query: write and the account's own rights.
const props = defineProps({ table: String })
const router = useRouter()
const writable = computed(() => state.session?.query === 'write')

const setup = ref(null)
const error = ref('')
// The table's triggers, in the database's own words, to read.
const triggers = ref(null) // null until read
async function load() {
  api.routines().then((r) => (triggers.value = (r.routines || []).filter((x) => x.kind === 'trigger' && x.table === props.table)), () => (triggers.value = []))
  try {
    setup.value = await api.setup()
  } catch (e) {
    error.value = e.message
  }
}
load()
watch(() => props.table, load)
const driver = computed(() => setup.value?.database.driver || 'sqlite')
const t = computed(() => setup.value?.tables.find((x) => x.name === props.table))
const label = computed(() => state.schema?.tables.find((x) => x.name === props.table)?.label || props.table)
// The way back, as on a record's page: to the table's list.
const back = computed(() => backTo([], props.table))

// run sends a change, then rereads the database so every page shows it.
const busy = ref(false)
const panelError = ref('')
async function run(statement, done) {
  busy.value = true
  panelError.value = ''
  try {
    await api.query(statement, true)
    await loadSchema()
    await load()
    done?.()
    return true
  } catch (e) {
    // Most databases let only a table's owner change its structure: say so,
    // since "not allowed" alone reads like a missing right to the rows.
    const msg = e.status === 403 ? e.message + ". Changing a table's structure takes its owner's rights (or a superuser's)." : e.message
    // In the side panel the error shows right there; a delete has no panel.
    if (panel.value?.isOpen()) panelError.value = msg
    else toast(msg, 'error')
    return false
  } finally {
    busy.value = false
  }
}

// One side panel for every form; kind says which.
const panel = ref(null)
const kind = ref('')
const form = ref({})
// The panel opens after its fields are drawn, so the name field (marked
// autofocus) is there for the dialog to put the cursor in, as on other forms.
async function open(k, values = {}) {
  kind.value = k
  panelError.value = ''
  tried.value = false
  form.value = { name: '', type: sql.types[driver.value][0], custom: '', nullable: true, dflt: '', columns: [], unique: false, ...values }
  await nextTick()
  panel.value.open()
}
const titles = { column: 'Add a column', rename: 'Rename the column', index: 'Add an index', table: 'Rename the table', type: 'Change the type' }
// A column may be empty, as the model knows it.
const nullable = (name) => !!state.schema?.tables.find((x) => x.name === props.table)?.columns.find((c) => c.name === name)?.nullable
// Changing a type: MySQL's MODIFY rewrites the whole column, so its default,
// AUTO_INCREMENT and comment are read first and restated.
async function openType(c) {
  open('type', { from: c.name, type: sql.types[driver.value][0], keep: { nullable: nullable(c.name) } })
  if (driver.value === 'mysql') {
    try {
      const esc = (s) => s.replaceAll("'", "''")
      const r = await api.query(`SELECT COLUMN_DEFAULT, EXTRA, COLUMN_COMMENT FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = '${esc(props.table)}' AND COLUMN_NAME = '${esc(c.name)}'`)
      const row = Object.fromEntries(r.columns.map((name, i) => [name, r.rows[0]?.[i]]))
      form.value.keep = sql.mysqlKeep(row, nullable(c.name))
    } catch (e) {
      panelError.value = "Couldn't read the column's default and comment first: " + e.message
    }
  }
}
const nameProblem = computed(() => (['column', 'rename', 'table'].includes(kind.value) ? sql.goodName(form.value.name || '') : ''))
const statement = computed(() => {
  const f = form.value
  const table = props.table
  switch (kind.value) {
    case 'column':
      return sql.addColumn(driver.value, table, { name: f.name || 'new_column', type: f.type === 'other' ? f.custom || 'TEXT' : f.type, nullable: f.nullable, dflt: f.dflt })
    case 'rename':
      return sql.renameColumn(driver.value, table, f.from, f.name || f.from)
    case 'index':
      return sql.addIndex(driver.value, table, { name: sql.indexName(table, f.columns.length ? f.columns : ['column'], f.unique), columns: f.columns.length ? f.columns : ['column'], unique: f.unique })
    case 'table':
      return sql.renameTable(driver.value, table, f.name || table)
    case 'type':
      return sql.changeType(driver.value, table, f.from, f.type === 'other' ? f.custom || 'TEXT' : f.type, f.keep) || String()
  }
  return ''
})
// What stops the change, in words. The button stays enabled, as on the
// record form: pressing it early shows this instead of doing nothing.
const problem = computed(() => nameProblem.value || (kind.value === 'index' && !form.value.columns.length ? 'Pick at least one column.' : ''))
const tried = ref(false)
const nameInput = ref(null)
const nameShown = computed(() => !!nameProblem.value && (tried.value || !!form.value.name))
async function submit() {
  if (busy.value) return
  tried.value = true
  if (problem.value) return nameInput.value?.focus()
  const renamed = kind.value === 'table' ? form.value.name : ''
  await run(statement.value, () => {
    panel.value.close()
    toast('Done.', 'done')
    if (renamed) router.replace(`/t/${renamed}/structure`)
  })
}
const hideMenu = (i) => document.getElementById(`col-menu-${i}`)?.hidePopover()
function toggleColumn(name) {
  const cols = form.value.columns
  form.value.columns = cols.includes(name) ? cols.filter((c) => c !== name) : [...cols, name]
}

// Deleting asks first, showing the SQL; a whole table needs its name typed.
const confirm = ref(null)
async function dropColumn(c) {
  const s = sql.dropColumn(driver.value, props.table, c.name)
  if (await confirm.value.ask(`Delete the column ${c.name}?`, `Every value in it goes too. This runs:\n${s}`)) run(s, () => toast('Column deleted.', 'done'))
}
async function dropIndex(ix) {
  const s = sql.dropIndex(driver.value, props.table, ix.name)
  if (await confirm.value.ask(`Delete the index ${ix.name}?`, `The rows stay; finding them may get slower. This runs:\n${s}`)) run(s, () => toast('Index deleted.', 'done'))
}
async function dropTable() {
  const s = sql.dropTable(driver.value, props.table)
  if (await confirm.value.ask(`Delete the table ${props.table}?`, `The table and every row in it go, for good. This runs:\n${s}`, 'Delete the table', true, props.table)) {
    run(s, () => {
      toast('Table deleted.', 'done')
      router.replace('/')
    })
  }
}
</script>

<template>
  <div>
    <router-link :to="back.to" class="a a-color-reset inline-flex flex-items-center flex-gap-4 text-body-3 text-secondary hover-text-primary margin-bottom-8">
      <Icon name="back" :size="14" /> {{ back.label }}
    </router-link>
    <PageHeader :title="label + ': structure'">
      The columns and indexes of <code>{{ table }}</code>. Each change shows the SQL it runs.
      <template v-if="writable && t" #actions>
        <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface padding-x-12" @click="open('table', { name: table })">Rename</button>
        <button type="button" class="button button-sm bg-raised border-subtle text-red-dark-1 hover-bg-surface padding-x-12" @click="dropTable">Delete the table</button>
      </template>
    </PageHeader>

    <p v-if="writable && setup && driver === 'sqlite'" class="text-body-3 text-muted margin-bottom-12">SQLite can't change a column's type in place; that takes a new table and copying the rows over.</p>
    <p v-if="!writable" class="bg-surface border border-subtle rounded-8 padding-x-16 padding-y-12 text-body-2 text-secondary margin-bottom-16">Changing the structure runs SQL like the query page does, so it needs <code>query: write</code> in the config. You can still look.</p>
    <p v-if="error" class="error-message">{{ error }}</p>
    <p v-else-if="setup && !t" class="text-body-2 text-secondary">There's no table called {{ table }} here, or this account can't see it.</p>
    <div v-else-if="!setup" aria-busy="true" inert>
      <h2 class="text-body-1 font-weight-700 text-primary margin-bottom-8">Columns</h2>
      <div class="skeleton bg-raised border border-subtle rounded-8">
        <div v-for="i in 6" :key="i" class="padding-x-16 padding-y-8 text-body-2" :class="{ 'border-top border-subtle': i > 1 }">
          <span class="block margin-bottom-4"><span>a_column_name</span></span>
          <span class="block text-body-3"><span>its type · notes</span></span>
        </div>
      </div>
    </div>

    <template v-if="t">
      <div class="flex flex-items-center flex-justify-between margin-bottom-8">
        <h2 class="text-body-1 font-weight-700 text-primary">Columns</h2>
        <button v-if="writable" type="button" class="button button-sm bg-primary-1 border-primary-1 text-white hover-bg-primary-2 font-weight-600 flex flex-items-center flex-gap-4 padding-x-12" @click="open('column')"><Icon name="plus" :size="14" /> Add a column</button>
      </div>
      <!-- One row per column, two lines like the indexes below: the name, then
           its type and notes. Its changes sit in a menu, so they stay in reach
           on a phone (a table put them off-screen to the right). -->
      <div class="bg-raised border border-subtle rounded-8 margin-bottom-24">
        <div v-for="(c, i) in t.columns" :key="c.name" class="flex flex-items-center flex-gap-12 padding-x-16 padding-y-8 text-body-2" :class="{ 'border-top border-subtle': i }">
          <span class="grow-1 min-width-0">
            <span class="block text-primary text-ellipsis" data-mono>{{ c.name }}</span>
            <span class="block text-body-3 text-muted" style="overflow-wrap: anywhere">{{ [c.db_type, c.name === t.primary_key && 'key', c.required && 'required', c.relation && 'links to ' + c.relation.table, c.hidden && 'hidden'].filter(Boolean).join(' · ') }}</span>
          </span>
          <template v-if="writable">
            <button type="button" :popovertarget="`col-menu-${i}`" class="inline-flex flex-items-center flex-justify-center size-32px shrink-0 rounded-4 bg-transparent border-none cursor-pointer text-muted hover-text-primary hover-bg-surface" :aria-label="`Change ${c.name}`"><Icon name="more" :size="16" /></button>
            <div :id="`col-menu-${i}`" popover class="menu menu-end padding-4 bg-raised border border-subtle rounded-8 shadow-3">
              <button type="button" class="flex flex-items-center flex-gap-8 width-100 text-left bg-transparent border-none padding-x-12 padding-y-8 rounded-4 cursor-pointer text-body-2 hover-bg-surface text-nowrap text-primary" @click="hideMenu(i); open('rename', { from: c.name, name: c.name })"><Icon name="edit" :size="16" /> Rename</button>
              <button v-if="driver !== 'sqlite'" type="button" class="flex flex-items-center flex-gap-8 width-100 text-left bg-transparent border-none padding-x-12 padding-y-8 rounded-4 cursor-pointer text-body-2 hover-bg-surface text-nowrap text-primary" @click="hideMenu(i); openType(c)"><Icon name="columns" :size="16" /> Change type</button>
              <template v-if="c.name !== t.primary_key">
                <div class="border-top border-subtle margin-y-4" role="separator"></div>
                <button type="button" class="flex flex-items-center flex-gap-8 width-100 text-left bg-transparent border-none padding-x-12 padding-y-8 rounded-4 cursor-pointer text-body-2 hover-bg-surface text-nowrap text-red-dark-1" @click="hideMenu(i); dropColumn(c)"><Icon name="trash" :size="16" /> Delete</button>
              </template>
            </div>
          </template>
        </div>
      </div>

      <div class="flex flex-items-center flex-justify-between margin-bottom-8">
        <h2 class="text-body-1 font-weight-700 text-primary">Indexes</h2>
        <button v-if="writable" type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface font-weight-600 flex flex-items-center flex-gap-4 padding-x-12" @click="open('index')"><Icon name="plus" :size="14" /> Add an index</button>
      </div>
      <p v-if="!t.indexes?.length" class="text-body-2 text-secondary">None yet. An index makes finding rows by its columns fast; a unique one also refuses repeats.</p>
      <div v-else class="bg-raised border border-subtle rounded-8">
        <div v-for="(ix, i) in t.indexes" :key="ix.name" class="flex flex-items-center flex-gap-12 padding-x-16 padding-y-8 text-body-2" :class="{ 'border-top border-subtle': i }">
          <span class="grow-1 min-width-0">
            <span class="block text-primary text-ellipsis" data-mono>{{ ix.columns.join(', ') }}</span>
            <span class="block text-body-3 text-muted">{{ [ix.primary ? 'the key' : ix.unique ? 'unique' : 'index', ix.partial && 'some rows only'].filter(Boolean).join(' · ') }} · {{ ix.name }}</span>
          </span>
          <button v-if="writable && !ix.primary" type="button" class="button button-sm bg-transparent border-transparent text-red-dark-1 padding-x-8" @click="dropIndex(ix)">Delete</button>
        </div>
      </div>
    </template>

    <template v-if="t && triggers">
      <h2 class="text-body-1 font-weight-700 text-primary margin-top-24 margin-bottom-8">Triggers</h2>
      <p v-if="!triggers.length" class="text-body-2 text-secondary">None yet. A trigger made with SQL on the query page shows here, to read.</p>
      <div v-else class="bg-raised border border-subtle rounded-8">
        <details v-for="(tr, i) in triggers" :key="tr.name" :class="{ 'border-top border-subtle': i }">
          <summary class="flex flex-items-center flex-gap-8 padding-x-16 padding-y-8 cursor-pointer text-body-2 text-primary"><span class="grow-1" data-mono>{{ tr.name }}</span><Icon name="down" :size="14" class="rotate-when-open text-muted" /></summary>
          <pre class="bg-surface border-top border-subtle padding-12 text-body-3 overflow-auto" style="white-space: pre-wrap">{{ tr.definition }}</pre>
        </details>
      </div>
      <p v-if="triggers.length" class="text-body-3 text-muted margin-top-4">To change one, use the query page: drop it and make it again.</p>
    </template>

    <SidePanel ref="panel" :title="titles[kind]" @submit="submit">
      <template v-if="kind === 'column'">
        <div>
          <label class="block"><span class="block text-body-3 font-weight-600 text-primary margin-bottom-4">Name</span><input ref="nameInput" v-model="form.name" class="field" autocapitalize="off" spellcheck="false" :aria-invalid="nameShown ? 'true' : null" placeholder="e.g. delivery_note" autofocus></label>
          <span v-if="nameShown" class="error-message block margin-top-4">{{ nameProblem }}</span>
        </div>
        <label class="block"><span class="block text-body-3 font-weight-600 text-primary margin-bottom-4">Type</span>
          <select v-model="form.type" class="field">
            <option v-for="ty in sql.types[driver]" :key="ty" :value="ty">{{ ty }}</option>
            <option value="other">Another type...</option>
          </select>
        </label>
        <input v-if="form.type === 'other'" v-model="form.custom" class="field" placeholder="Any type this database knows" aria-label="Type" data-mono>
        <label class="flex flex-items-center flex-gap-8 text-body-2 text-primary"><input v-model="form.nullable" type="checkbox"> Can be left empty</label>
        <label class="block"><span class="block text-body-3 font-weight-600 text-primary margin-bottom-4">Default, as SQL (optional)</span><input v-model="form.dflt" class="field" placeholder="e.g. 0, 'draft' or CURRENT_TIMESTAMP" data-mono></label>
        <p v-if="!form.nullable && !form.dflt" class="text-body-3 text-muted">A column that can't be empty needs a default when the table already has rows.</p>
      </template>
      <template v-else-if="kind === 'rename' || kind === 'table'">
        <div>
          <label class="block"><span class="block text-body-3 font-weight-600 text-primary margin-bottom-4">New name</span><input ref="nameInput" v-model="form.name" class="field" autocapitalize="off" spellcheck="false" :aria-invalid="nameShown ? 'true' : null" autofocus></label>
          <span v-if="nameShown" class="error-message block margin-top-4">{{ nameProblem }}</span>
        </div>
        <p class="text-body-3 text-muted">Code and queries that use the old name stop working until they're changed too.</p>
      </template>
      <template v-else-if="kind === 'type'">
        <p class="text-body-2 text-secondary">Column <code>{{ form.from }}</code>, now <code>{{ t?.columns.find((c) => c.name === form.from)?.db_type }}</code>.</p>
        <label class="block"><span class="block text-body-3 font-weight-600 text-primary margin-bottom-4">New type</span>
          <select v-model="form.type" class="field">
            <option v-for="ty in sql.types[driver]" :key="ty" :value="ty">{{ ty }}</option>
            <option value="other">Another type...</option>
          </select>
        </label>
        <input v-if="form.type === 'other'" v-model="form.custom" class="field" placeholder="Any type this database knows" aria-label="Type" data-mono>
        <p class="text-body-3 text-muted">The database converts every value; if one doesn't fit the new type, nothing changes and it says which.</p>
      </template>
      <template v-else-if="kind === 'index'">
        <span class="block text-body-3 font-weight-600 text-primary">Columns, in order</span>
        <div class="flex flex-column flex-gap-4">
          <label v-for="c in t?.columns || []" :key="c.name" class="flex flex-items-center flex-gap-8 text-body-2 text-primary"><input type="checkbox" :checked="form.columns.includes(c.name)" @change="toggleColumn(c.name)"> <span data-mono>{{ c.name }}</span><span v-if="form.columns.includes(c.name)" class="text-body-4 text-muted">{{ form.columns.indexOf(c.name) + 1 }}</span></label>
        </div>
        <span v-if="tried && !form.columns.length" class="error-message">Pick at least one column.</span>
        <label class="flex flex-items-center flex-gap-8 text-body-2 text-primary"><input v-model="form.unique" type="checkbox"> Unique: refuse two rows with the same values</label>
      </template>
      <div>
        <span class="block text-body-3 font-weight-600 text-primary margin-bottom-4">This runs</span>
        <pre class="bg-surface border border-subtle rounded-8 padding-12 text-body-3" style="white-space: pre-wrap; overflow-wrap: anywhere">{{ statement }}</pre>
      </div>
      <p v-if="panelError" class="error-message">{{ panelError }}</p>
      <template #actions>
        <button type="button" class="button grow-1 bg-raised border-subtle text-primary hover-bg-surface" @click="panel.close()">Cancel</button>
        <button type="submit" class="button grow-1 bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600" :disabled="busy">{{ busy ? 'Running...' : 'Run' }}</button>
      </template>
    </SidePanel>
    <ConfirmDialog ref="confirm" />
  </div>
</template>
