<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api.js'
import { download } from '../download.js'
import { state, table, column, toast, knownLabel, fetchLabels } from '../state.js'
import { inlineEditable, saveCell, whyNotInline } from '../inline.js'
import { readSort, writeSort, readFilters, activeFilters, optionLabel, isEmpty } from '../format.js'
import DataTable from '../components/DataTable.vue'
import ListSkeleton from '../components/ListSkeleton.vue'
import Pager from '../components/Pager.vue'
import FilterField from '../components/FilterField.vue'
import FieldInput from '../components/FieldInput.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import SidePanel from '../components/SidePanel.vue'
import ImportPanel from '../components/ImportPanel.vue'
import Icon from '../components/Icon.vue'
import PageHeader from '../components/PageHeader.vue'
import { isPinned, togglePin } from '../pins.js'
import { withFrom, trail, backTo } from '../back.js'
import { chosen, setColumns } from '../columns.js'
import NotFound from './NotFound.vue'

const PER_PAGE = 50
const route = useRoute()
const router = useRouter()
const t = computed(() => table(route.params.table))

// The list's state lives in the URL, so it survives a reload and can be shared.
const search = computed(() => (typeof route.query.q === 'string' ? route.query.q : ''))
const filters = computed(() => readFilters(route.query.f))
const defaultSort = computed(() => (t.value?.sort.column ? { column: t.value.sort.column, desc: t.value.sort.desc } : null))
const sort = computed(() => readSort(route.query.s) || defaultSort.value)
// A toolbar button whose setting differs from the table's own default shows
// it, in blue: a sort other than the table's, any filter, columns of your own.
const sortChanged = computed(() => writeSort(sort.value) !== writeSort(defaultSort.value))
const changed = (on) => (on ? 'border-primary-1 text-primary-1' : 'border-subtle text-primary')
const page = computed(() => Math.max(1, Number(route.query.p) || 1))

const result = ref(null)
const error = ref('')
const loading = ref(false)
const selected = ref(new Set())
const searchText = ref(search.value)

// The list's columns: this person's pick from the Columns menu, if any
// (kept in this browser), or the team's set. Always the key first, then
// the table's own order.
const picked = computed(() => {
  const mine = chosen[t.value.name]
  const names = Array.isArray(mine) ? mine.filter((n) => column(t.value, n)) : []
  return names.length ? names : null
})
const shown = computed(() => picked.value || t.value.list_columns)
const columns = computed(() => shown.value.map((n) => ({ key: n, ...column(t.value, n) })))
function inOrder(names) {
  const want = new Set(names)
  const all = t.value.columns.map((c) => c.name).filter((n) => want.has(n))
  return [...all.filter((n) => n === t.value.primary_key), ...all.filter((n) => n !== t.value.primary_key)]
}
function toggleColumn(name) {
  const set = new Set(shown.value)
  if (set.has(name)) set.delete(name)
  else set.add(name)
  if (set.size) setColumns(t.value.name, inOrder([...set]))
}
const showAll = () => setColumns(t.value.name, inOrder(t.value.columns.map((c) => c.name)))
const resetColumns = () => setColumns(t.value.name, null)
const filterable = computed(() => t.value.columns.filter((c) => c.filter !== 'none'))

function setQuery(patch) {
  const q = { ...route.query, ...patch }
  for (const k of Object.keys(q)) if (q[k] === undefined || q[k] === '') delete q[k]
  router.replace({ query: q })
}

let seq = 0
async function load() {
  if (!t.value) return
  const mine = ++seq
  loading.value = true
  try {
    const res = await api.list(t.value.name, { page: page.value, per_page: PER_PAGE, sort: sort.value, search: search.value, filters: filters.value })
    if (mine !== seq) return // a newer request is on its way
    result.value = res
    error.value = ''
    const known = new Set(res.rows.map((r) => r.id))
    selected.value = new Set([...selected.value].filter((id) => known.has(id)))
  } catch (e) {
    if (mine === seq) error.value = e.message
  } finally {
    if (mine === seq) loading.value = false
  }
}
watch(() => [route.params.table, route.query], load, { immediate: true, deep: true })

let searchTimer
watch(searchText, (v) => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => setQuery({ q: v.trim() || undefined, p: undefined }), 250)
})

function onSort(s) {
  setQuery({ s: writeSort(s), p: undefined })
}

// The sort menu names the order in words: "Joined on, newest first".
const sortMenu = ref(null)
const tableMenu = ref(null)

const importPanel = ref(null)

// Every row at once, after typing the table's name; the database's links
// still apply.
async function emptyTable() {
  tableMenu.value?.hidePopover()
  const n = result.value?.total
  const ok = await confirm.value.ask(`Empty ${t.value.label}?`, `This deletes every row${n ? ` (${n.toLocaleString()})` : ''} for good. If other tables still point to some of them, the database refuses and nothing is deleted.`, 'Delete every row', true, t.value.name)
  if (!ok) return
  try {
    const r = await api.emptyTable(t.value.name, t.value.name)
    toast(`Deleted ${r.deleted.toLocaleString()} ${r.deleted === 1 ? 'row' : 'rows'}.`, 'done')
    load()
  } catch (e) {
    toast(e.message, 'error')
  }
}

// The list as it is now (search, filters, sort), every row, as a file:
// CSV, or Excel (.xlsx).
async function downloadFile(format) {
  tableMenu.value?.hidePopover()
  toast('Preparing the download. A big table can take a minute.')
  try {
    const params = { sort: sort.value, search: search.value, filters: filters.value }
    await download(`${t.value.name}.${format}`, () => api.listFile(t.value.name, params, format))
  } catch (e) {
    toast(e.message, 'error')
  }
}
// The table itself and every row, as SQL that makes it again: there when
// the query page is, since it reads every column the same way.
async function downloadSQL() {
  tableMenu.value?.hidePopover()
  toast('Preparing the download. A big table can take a minute.')
  try {
    await download(`${t.value.name}.sql`, () => api.sqlFile(t.value.name))
  } catch (e) {
    toast(e.message, 'error')
  }
}
function orderWords(c, desc) {
  if (!c) return ''
  if (['int', 'decimal'].includes(c.type)) return desc ? 'high to low' : 'low to high'
  if (['date', 'datetime', 'time'].includes(c.type)) return desc ? 'newest first' : 'oldest first'
  if (c.type === 'bool') return desc ? 'yes first' : 'no first'
  return desc ? 'Z to A' : 'A to Z'
}
const sortLabel = computed(() => {
  const c = sort.value && column(t.value, sort.value.column)
  return c ? `${c.label}, ${orderWords(c, sort.value.desc)}` : 'Unsorted'
})
function pickSort(name, desc) {
  onSort({ column: name, desc })
  sortMenu.value?.hidePopover()
}

// Filters: edited as a draft in the panel, applied all at once.
const filterPanel = ref(null)
const draft = reactive({})
// How many rows each choice has, for the list as it is filtered now.
const counts = ref({})
function openFilters() {
  for (const k of Object.keys(draft)) delete draft[k]
  Object.assign(draft, JSON.parse(JSON.stringify(filters.value)))
  filterPanel.value.open()
  counts.value = {}
  api
    .counts(t.value.name, { search: search.value, filters: filters.value })
    .then((res) => (counts.value = res.counts))
    .catch(() => {}) // the panel works without numbers
}
function applyFilters() {
  const f = activeFilters(draft)
  setQuery({ f: Object.keys(f).length ? JSON.stringify(f) : undefined, p: undefined })
  filterPanel.value.close()
}
function removeFilter(name) {
  const f = { ...filters.value }
  delete f[name]
  setQuery({ f: Object.keys(f).length ? JSON.stringify(f) : undefined, p: undefined })
}
function clearAll() {
  searchText.value = ''
  setQuery({ f: undefined, q: undefined, p: undefined })
}

// Chips name each active filter in words: "Outlet: Downtown, Airport".
watch(
  filters,
  (f) => {
    for (const [name, v] of Object.entries(f)) {
      const c = column(t.value, name)
      if (c?.relation && Array.isArray(v)) fetchLabels(t.value.name, name, v).catch(() => {})
    }
  },
  { immediate: true },
)
function describe(name, v) {
  const c = column(t.value, name)
  if (!c && name.includes('.') && Array.isArray(v)) {
    // A group opened from a grouped view: "Outlet city: Jakarta".
    const g = state.schema.views.find((x) => x.table === t.value.name && x.group_by?.key === name)?.group_by
    const [tn, cn] = name.split('.')
    const l = g?.label || `${column(table(tn), cn)?.label || cn} (${table(tn)?.label || tn})`
    return `${l}: ${v.map((x) => (x === null ? 'None' : x)).join(', ')}`
  }
  if (!c) return name
  const l = c.label
  if (c.filter === 'contains') return `${l} contains "${v}"`
  if (c.filter === 'range') {
    if (!isEmpty(v.min) && !isEmpty(v.max)) return `${l}: ${v.min} to ${v.max}`
    return isEmpty(v.min) ? `${l}: up to ${v.max}` : `${l}: from ${v.min}`
  }
  if (c.filter === 'equals') return c.type === 'bool' ? `${l}: ${v ? 'Yes' : 'No'}` : `${l} is ${v}`
  if (Array.isArray(v)) {
    const names = v.map((x) => (x === null ? 'None' : c.relation ? knownLabel(t.value.name, name, x) ?? x : optionLabel(c, x)))
    return `${l}: ${names.length > 3 ? names.length + ' chosen' : names.join(', ')}`
  }
  return `${l}: ${v}`
}
const chips = computed(() => Object.entries(filters.value).map(([name, v]) => ({ name, text: describe(name, v) })))

// Selection and actions on many rows.
function toggle(id) {
  const s = new Set(selected.value)
  s.has(id) ? s.delete(id) : s.add(id)
  selected.value = s
}
function toggleAll(on) {
  selected.value = on ? new Set(result.value.rows.map((r) => r.id)) : new Set()
}

const confirm = ref(null)
async function deleteSelected() {
  const n = selected.value.size
  const ok = await confirm.value.ask(`Delete ${n} ${n === 1 ? 'row' : 'rows'}?`, `This removes them from ${t.value.label} for good. If the database refuses one, none are deleted.`)
  if (!ok) return
  try {
    const res = await api.bulkDelete(t.value.name, [...selected.value])
    toast(`Deleted ${res.affected} ${res.affected === 1 ? 'row' : 'rows'}.`, 'done')
    selected.value = new Set()
    load()
  } catch (e) {
    toast(e.message, 'error')
  }
}

const bulkPanel = ref(null)
const bulk = reactive({ column: '', value: null, error: '' })
const bulkColumn = computed(() => column(t.value, bulk.column))
function openBulk() {
  bulk.column = t.value.bulk_edit[0]
  bulk.value = null
  bulk.error = ''
  bulkPanel.value.open()
}
watch(
  () => bulk.column,
  () => {
    bulk.value = bulkColumn.value?.type === 'bool' ? false : null
    bulk.error = ''
  },
)
async function applyBulk() {
  try {
    const res = await api.bulkSet(t.value.name, [...selected.value], { [bulk.column]: bulk.value })
    toast(`Changed ${res.affected} ${res.affected === 1 ? 'row' : 'rows'}.`, 'done')
    bulkPanel.value.close()
    selected.value = new Set()
    load()
  } catch (e) {
    bulk.error = e.fields?.[bulk.column] || e.message
  }
}

// Changing one cell in place (double-click, on a screen with a mouse).
const canEditCell = (c) => inlineEditable(t.value, c)
const saveOne = (row, key, value) => saveCell(t.value, result.value.rows, row, key, value)

// A list opened from a record ("Open as a list") leads back to it.
const back = computed(() => (trail(route.query).length ? backTo(trail(route.query), route.params.table) : null))
const rowLink = (row) => (t.value.primary_key && row.id !== undefined && row.id !== null ? withFrom(`/t/${t.value.name}/r/${encodeURIComponent(row.id)}`, route.fullPath) : null)
const canBulk = computed(() => t.value?.primary_key && ((t.value.permissions.update && t.value.bulk_edit.length) || t.value.permissions.delete))

// The table menu's note for what the config file turns off.
const menuOffNote = computed(() => {
  const x = t.value
  if (!x) return ''
  const notes = []
  if (state.session?.query === 'off') notes.push('To turn on querying and Download as SQL, set query: read in the config file.')
  const per = [!x.import && x.permissions.create && 'import: true', !x.empty && x.permissions.delete && 'empty: true'].filter(Boolean)
  if (per.length) notes.push(`To turn on ${per.length === 2 ? 'Import and Empty' : per[0] === 'import: true' ? 'Import' : 'Empty'}, add ${per.join(' and ')} under this table in the config file.`)
  return notes.join(' ')
})
</script>

<template>
  <NotFound v-if="!t" title="Table not found" :detail="`There's no table called ${route.params.table} here, or the config hides it.`" />
  <template v-else>
    <router-link v-if="back" :to="back.to" class="a a-color-reset inline-flex flex-items-center flex-gap-4 text-body-3 text-secondary hover-text-primary margin-bottom-8">
      <Icon name="back" :size="14" /> {{ back.label }}
    </router-link>
    <PageHeader :title="t.label">
      <template v-if="result">{{ result.total.toLocaleString() }} {{ result.total === 1 ? 'row' : 'rows' }}<template v-if="chips.length || search"> match</template> · </template><template v-else-if="loading"><span class="skeleton">00 rows</span> · </template><code>{{ t.name }}</code><template v-if="t.comment"> · {{ t.comment }}</template>
      <template #actions>
        <button type="button" class="button button-sm bg-raised hover-bg-surface flex flex-items-center flex-gap-4 padding-x-12" :class="isPinned(t.name) ? 'border-primary-1 text-primary-1' : 'border-subtle text-secondary'" :aria-pressed="isPinned(t.name) ? 'true' : 'false'" @click="togglePin(t.name)">
          <Icon name="pin" :size="16" /> {{ isPinned(t.name) ? 'Pinned' : 'Pin' }}
        </button>
        <router-link v-if="t.permissions.create" :to="withFrom(`/t/${t.name}/new`, route.fullPath)" class="button button-sm bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600 flex flex-items-center flex-gap-4 padding-x-12">
          <Icon name="plus" :size="16" /> New
        </router-link>
      </template>
    </PageHeader>

    <div class="flex flex-items-center flex-gap-8 flex-wrap margin-bottom-12">
      <div class="relative grow-1 width-100-xs" data-searchbox>
        <span class="absolute top-0 bottom-0 left-0 flex flex-items-center flex-justify-center text-muted pointer-events-none" style="width: 32px"><Icon name="search" :size="16" /></span>
        <input v-model="searchText" class="field field-sm padding-left-32" type="search" :placeholder="'Search ' + t.label.toLowerCase()" :aria-label="'Search ' + t.label">
      </div>
      <!-- On a phone the buttons fill the row: Sort takes what's left, and a
           long sort ("Updated at, newest first") ends in "…" rather than
           spilling out. -->
      <div class="flex flex-items-center flex-gap-8 margin-left-auto width-100-xs">
        <button type="button" popovertarget="sort-menu" :class="changed(sortChanged)" class="button button-sm bg-raised hover-bg-surface flex flex-items-center flex-justify-center flex-gap-4 padding-x-12 min-width-0 grow-1-xs" :title="'Sort: ' + sortLabel">
          <Icon name="sort" :size="16" class="shrink-0" /><span class="text-nowrap text-ellipsis min-width-0">Sort: {{ sortLabel }}</span>
        </button>
        <div id="sort-menu" ref="sortMenu" popover class="menu menu-end padding-4 bg-raised border border-subtle rounded-8 shadow-3">
          <template v-for="c in columns" :key="c.key">
            <button
              v-for="desc in [false, true]"
              :key="c.key + desc"
              type="button"
              class="flex flex-items-center flex-gap-8 width-100 text-left bg-transparent border-none padding-x-12 padding-y-8 rounded-4 cursor-pointer text-body-2 hover-bg-surface"
              :class="sort?.column === c.key && sort.desc === desc ? 'text-primary-1 font-weight-600' : 'text-primary'"
              :aria-current="sort?.column === c.key && sort.desc === desc ? 'true' : null"
              @click="pickSort(c.key, desc)"
            >
              <span class="inline-flex" style="width: 16px"><Icon v-if="sort?.column === c.key && sort.desc === desc" name="check" :size="16" /></span>
              {{ c.label }}, {{ orderWords(c, desc) }}
            </button>
          </template>
        </div>
        <button v-if="filterable.length" type="button" :class="changed(chips.length)" class="button button-sm bg-raised hover-bg-surface flex flex-items-center flex-gap-4 padding-x-12 shrink-0" @click="openFilters">
          <Icon name="filter" :size="16" /> Filters
          <span v-if="chips.length" class="inline-flex flex-items-center flex-justify-center padding-x-4 rounded-4 text-body-4 font-weight-700 bg-primary-1 text-white" style="min-width: 18px; height: 18px">{{ chips.length }}</span>
        </button>
        <!-- Which columns the list shows, for this person, in this browser. -->
        <button type="button" popovertarget="columns-menu" :class="changed(picked)" class="button button-sm bg-raised hover-bg-surface padding-x-0 flex flex-items-center flex-justify-center shrink-0" style="width: var(--control-h)" aria-label="Columns" title="Columns"><Icon name="columns" :size="16" /></button>
        <div id="columns-menu" popover class="menu menu-end padding-4 bg-raised border border-subtle rounded-8 shadow-3 overflow-y-auto" style="max-height: 70vh">
          <div class="padding-x-12 padding-y-8 text-body-3 font-weight-600 text-muted">Show in the list</div>
          <label v-for="c in t.columns" :key="c.name" class="flex flex-items-center flex-gap-8 padding-x-12 padding-y-4 rounded-4 cursor-pointer text-body-2 text-primary hover-bg-surface text-nowrap">
            <input type="checkbox" :checked="shown.includes(c.name)" :disabled="shown.length === 1 && shown.includes(c.name)" @change="toggleColumn(c.name)">
            {{ c.label }}
          </label>
          <div v-if="shown.length < t.columns.length || picked" class="flex flex-items-center flex-gap-12 border-top border-subtle margin-top-4 padding-x-12 padding-top-8 padding-bottom-4">
            <button v-if="shown.length < t.columns.length" type="button" class="a text-body-3 font-weight-600" @click="showAll">Show all</button>
            <button v-if="picked" type="button" class="a text-body-3 font-weight-600" @click="resetColumns">Reset</button>
          </div>
        </div>
        <!-- Less frequent actions on the whole table. -->
        <button type="button" popovertarget="table-menu" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface padding-x-0 flex flex-items-center flex-justify-center shrink-0" style="width: var(--control-h)" aria-label="More actions"><Icon name="more" :size="16" /></button>
        <div id="table-menu" ref="tableMenu" popover class="menu menu-end padding-4 bg-raised border border-subtle rounded-8 shadow-3">
          <button v-if="state.session?.query === 'off'" type="button" class="flex flex-items-center flex-gap-8 width-100 text-left bg-transparent border-none padding-x-12 padding-y-8 rounded-4 cursor-pointer text-body-2 text-primary hover-bg-surface text-nowrap" disabled>
            <Icon name="terminal" :size="16" /> Query this table
          </button>
          <router-link v-else :to="{ path: '/query', query: { table: t.name } }" class="a a-color-reset flex flex-items-center flex-gap-8 width-100 padding-x-12 padding-y-8 rounded-4 text-body-2 text-primary hover-bg-surface text-nowrap" @click="tableMenu.hidePopover()">
            <Icon name="terminal" :size="16" /> Query this table
          </router-link>
          <router-link :to="`/t/${t.name}/structure`" class="a a-color-reset flex flex-items-center flex-gap-8 width-100 padding-x-12 padding-y-8 rounded-4 text-body-2 text-primary hover-bg-surface text-nowrap" @click="tableMenu.hidePopover()">
            <Icon name="columns" :size="16" /> {{ state.session?.query === 'write' ? 'Change the structure' : 'See the structure' }}
          </router-link>
          <router-link :to="`/diagram?table=${encodeURIComponent(t.name)}`" class="a a-color-reset flex flex-items-center flex-gap-8 width-100 padding-x-12 padding-y-8 rounded-4 text-body-2 text-primary hover-bg-surface text-nowrap" @click="tableMenu.hidePopover()">
            <Icon name="diagram" :size="16" /> See on the diagram
          </router-link>
          <div class="border-top border-subtle margin-y-4" role="separator"></div>
          <button type="button" class="flex flex-items-center flex-gap-8 width-100 text-left bg-transparent border-none padding-x-12 padding-y-8 rounded-4 cursor-pointer text-body-2 text-primary hover-bg-surface text-nowrap" @click="downloadFile('xlsx')">
            <Icon name="download" :size="16" /> {{ chips.length || search ? 'Download these rows (Excel)' : 'Download all rows (Excel)' }}
          </button>
          <button type="button" class="flex flex-items-center flex-gap-8 width-100 text-left bg-transparent border-none padding-x-12 padding-y-8 rounded-4 cursor-pointer text-body-2 text-primary hover-bg-surface text-nowrap" @click="downloadFile('csv')">
            <Icon name="download" :size="16" /> {{ chips.length || search ? 'Download these rows (CSV)' : 'Download all rows (CSV)' }}
          </button>
          <button type="button" class="flex flex-items-center flex-gap-8 width-100 text-left bg-transparent border-none padding-x-12 padding-y-8 rounded-4 cursor-pointer text-body-2 text-primary hover-bg-surface text-nowrap" :disabled="state.session?.query === 'off'" @click="downloadSQL">
            <Icon name="download" :size="16" /> Download the table as SQL
          </button>
          <button v-if="t.permissions.create" type="button" class="flex flex-items-center flex-gap-8 width-100 text-left bg-transparent border-none padding-x-12 padding-y-8 rounded-4 cursor-pointer text-body-2 text-primary hover-bg-surface text-nowrap" :disabled="!t.import" @click="tableMenu.hidePopover(); importPanel.open()">
            <Icon name="upload" :size="16" /> Import rows from CSV
          </button>
          <template v-if="t.permissions.delete">
            <div class="border-top border-subtle margin-y-4" role="separator"></div>
            <button type="button" class="flex flex-items-center flex-gap-8 width-100 text-left bg-transparent border-none padding-x-12 padding-y-8 rounded-4 cursor-pointer text-body-2 text-red-dark-1 hover-bg-surface text-nowrap" :disabled="!t.empty" @click="emptyTable">
              <Icon name="trash" :size="16" /> Empty the table
            </button>
          </template>
          <!-- The note takes the menu's width without widening it. -->
          <p v-if="menuOffNote" class="text-body-3 text-muted padding-x-12 padding-y-8 border-top border-subtle margin-top-4" style="width: 0; min-width: 100%; white-space: normal">{{ menuOffNote }}</p>
        </div>
      </div>
    </div>

    <div v-if="chips.length" class="flex flex-items-center flex-gap-8 flex-wrap margin-bottom-12">
      <span v-for="c in chips" :key="c.name" class="inline-flex flex-items-center flex-gap-4 text-nowrap height-24px padding-x-8 rounded-4 text-body-3 font-weight-500 bg-raised border border-subtle text-primary">
        {{ c.text }}
        <button type="button" class="inline-flex bg-transparent border-none padding-0 cursor-pointer text-muted hover-text-primary" :aria-label="'Remove filter: ' + c.text" @click="removeFilter(c.name)"><Icon name="close" :size="12" /></button>
      </span>
      <button type="button" class="bg-transparent border-none padding-0 cursor-pointer text-body-3 font-weight-600 text-primary-1" @click="clearAll">Clear all</button>
    </div>

    <div v-if="selected.size" class="sticky top-0 z-2 flex flex-items-center flex-gap-12 flex-wrap bg-inverse text-inverse rounded-8 padding-x-16 padding-y-8 margin-bottom-12">
      <span class="text-body-2 font-weight-600 grow-1">{{ selected.size }} selected</span>
      <button v-if="t.permissions.update && t.bulk_edit.length" type="button" class="button button-sm bg-transparent border-white-40 text-inverse flex flex-items-center flex-gap-4 padding-x-12" @click="openBulk"><Icon name="edit" :size="16" /> Change</button>
      <button v-if="t.permissions.delete" type="button" class="button button-sm bg-red-1 border-red-1 text-white flex flex-items-center flex-gap-4 padding-x-12" @click="deleteSelected"><Icon name="trash" :size="16" /> Delete</button>
      <button type="button" class="button button-sm bg-transparent border-transparent text-inverse padding-x-8" aria-label="Unselect all" @click="selected = new Set()"><Icon name="close" :size="16" /></button>
    </div>

    <div v-if="error" class="flex flex-items-center bg-red-light-1 text-red-dark-1 border border-subtle rounded-8 padding-x-16 padding-y-12 margin-bottom-12 text-body-2">{{ error }}</div>

    <template v-if="result">
      <DataTable
        :columns="columns"
        :rows="result.rows"
        :sort="sort"
        :selectable="!!canBulk"
        :selected="selected"
        :row-link="rowLink"
        :primary-key="t.primary_key"
        :display="t.display"
        :label="t.label"
        :table="t.name"
        :editable="canEditCell"
        :why-not="(c) => whyNotInline(t, c)"
        :save-cell="saveOne"
        :style="loading ? 'opacity: 0.6' : ''"
        @sort="onSort"
        @toggle="toggle"
        @toggle-all="toggleAll"
      >
        <template #empty>
          <div class="padding-32 text-center text-body-2 text-secondary">
            <template v-if="chips.length || search">Nothing matches. <button type="button" class="a text-primary-1" @click="clearAll">Clear the search and filters</button></template>
            <template v-else>{{ t.label }} is empty.</template>
          </div>
        </template>
      </DataTable>
      <Pager :page="result.page" :per-page="result.per_page" :total="result.total" @page="setQuery({ p: $event > 1 ? String($event) : undefined })" />
    </template>
    <ListSkeleton v-else-if="loading" :columns="columns" />

    <SidePanel ref="filterPanel" title="Filters" @submit="applyFilters">
      <div v-for="c in filterable" :key="c.name">
        <label :for="'f-' + c.name" class="block text-body-3 font-weight-600 text-primary margin-bottom-4">{{ c.label }}</label>
        <FilterField :id="'f-' + c.name" :table="t.name" :column="c" :counts="counts[c.name]" v-model="draft[c.name]" />
      </div>
      <template #actions>
        <button type="button" class="button grow-1 bg-raised border-subtle text-primary hover-bg-surface" @click="Object.keys(draft).forEach((k) => delete draft[k])">Reset</button>
        <button type="submit" class="button grow-1 bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600">Apply</button>
      </template>
    </SidePanel>

    <SidePanel ref="bulkPanel" :title="`Change ${selected.size} ${selected.size === 1 ? 'row' : 'rows'}`" @submit="applyBulk">
      <div>
        <label for="bulk-col" class="block text-body-3 font-weight-600 text-primary margin-bottom-4">Set</label>
        <select id="bulk-col" v-model="bulk.column" class="field">
          <option v-for="n in t.bulk_edit" :key="n" :value="n">{{ column(t, n).label }}</option>
        </select>
      </div>
      <div v-if="bulkColumn">
        <label for="bulk-value" class="block text-body-3 font-weight-600 text-primary margin-bottom-4">To</label>
        <FieldInput id="bulk-value" :table="t.name" :column="bulkColumn" v-model="bulk.value" :error="bulk.error" />
      </div>
      <template #actions>
        <button type="button" class="button grow-1 bg-raised border-subtle text-primary hover-bg-surface" @click="bulkPanel.close()">Cancel</button>
        <button type="submit" class="button grow-1 bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600">Change</button>
      </template>
    </SidePanel>

    <ImportPanel ref="importPanel" :table="t" @imported="load" />
    <ConfirmDialog ref="confirm" />
  </template>
</template>
