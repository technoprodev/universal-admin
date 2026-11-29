<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api.js'
import { table, column, toast, knownLabel, fetchLabels } from '../state.js'
import { readSort, writeSort, readFilters, activeFilters, optionLabel, isEmpty } from '../format.js'
import DataTable from '../components/DataTable.vue'
import Pager from '../components/Pager.vue'
import FilterField from '../components/FilterField.vue'
import FieldInput from '../components/FieldInput.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import Icon from '../components/Icon.vue'

const PER_PAGE = 50
const route = useRoute()
const router = useRouter()
const t = computed(() => table(route.params.table))

// The list's state lives in the URL, so it survives a reload and can be shared.
const search = computed(() => (typeof route.query.q === 'string' ? route.query.q : ''))
const filters = computed(() => readFilters(route.query.f))
const sort = computed(() => readSort(route.query.s) || (t.value?.sort.column ? { column: t.value.sort.column, desc: t.value.sort.desc } : null))
const page = computed(() => Math.max(1, Number(route.query.p) || 1))

const result = ref(null)
const error = ref('')
const loading = ref(false)
const selected = ref(new Set())
const searchText = ref(search.value)

const columns = computed(() => t.value.list_columns.map((n) => ({ key: n, ...column(t.value, n) })))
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

// Filters: edited as a draft in the dialog, applied all at once.
const filterDialog = ref(null)
const draft = reactive({})
function openFilters() {
  for (const k of Object.keys(draft)) delete draft[k]
  Object.assign(draft, JSON.parse(JSON.stringify(filters.value)))
  filterDialog.value.showModal()
}
function applyFilters() {
  const f = activeFilters(draft)
  setQuery({ f: Object.keys(f).length ? JSON.stringify(f) : undefined, p: undefined })
  filterDialog.value.close()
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
    toast(`Deleted ${res.affected} ${res.affected === 1 ? 'row' : 'rows'}.`)
    selected.value = new Set()
    load()
  } catch (e) {
    toast(e.message, 'error')
  }
}

const bulkDialog = ref(null)
const bulk = reactive({ column: '', value: null, error: '' })
const bulkColumn = computed(() => column(t.value, bulk.column))
function openBulk() {
  bulk.column = t.value.bulk_edit[0]
  bulk.value = null
  bulk.error = ''
  bulkDialog.value.showModal()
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
    toast(`Changed ${res.affected} ${res.affected === 1 ? 'row' : 'rows'}.`)
    bulkDialog.value.close()
    selected.value = new Set()
    load()
  } catch (e) {
    bulk.error = e.fields?.[bulk.column] || e.message
  }
}

const rowLink = (row) => (t.value.primary_key && row.id !== undefined && row.id !== null ? `/t/${t.value.name}/r/${encodeURIComponent(row.id)}` : null)
const canBulk = computed(() => t.value?.primary_key && ((t.value.permissions.update && t.value.bulk_edit.length) || t.value.permissions.delete))
</script>

<template>
  <p v-if="!t" class="text-body-2 text-secondary">There's no table called "{{ route.params.table }}". <router-link to="/" class="a">Back to the start</router-link></p>
  <template v-else>
    <div class="flex flex-items-center flex-justify-between flex-gap-12 flex-wrap margin-bottom-16">
      <div>
        <h1 class="h4 font-weight-700 text-primary">{{ t.label }}</h1>
        <p v-if="result" class="text-body-3 text-muted">{{ result.total.toLocaleString() }} {{ result.total === 1 ? 'row' : 'rows' }}<template v-if="chips.length || search"> match</template></p>
      </div>
      <router-link v-if="t.permissions.create" :to="`/t/${t.name}/new`" class="button bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600 flex flex-items-center flex-gap-8 padding-x-16">
        <Icon name="plus" :size="18" /> New
      </router-link>
    </div>

    <div class="flex flex-items-center flex-gap-8 flex-wrap margin-bottom-12">
      <div class="relative grow-1" style="max-width: 420px">
        <span class="absolute top-0 bottom-0 left-0 flex flex-items-center flex-justify-center text-muted" style="width: 40px; pointer-events: none"><Icon name="search" :size="18" /></span>
        <input v-model="searchText" class="field padding-left-40" type="search" :placeholder="'Search ' + t.label.toLowerCase()" :aria-label="'Search ' + t.label">
      </div>
      <button v-if="filterable.length" type="button" class="button bg-raised border-subtle text-primary hover-bg-surface flex flex-items-center flex-gap-8 padding-x-16" @click="openFilters">
        <Icon name="filter" :size="18" /> Filters
        <span v-if="chips.length" class="inline-flex flex-items-center flex-justify-center height-24px padding-x-8 rounded-8 text-body-3 font-weight-600 bg-primary-1 text-white">{{ chips.length }}</span>
      </button>
    </div>

    <div v-if="chips.length" class="flex flex-items-center flex-gap-8 flex-wrap margin-bottom-12">
      <span v-for="c in chips" :key="c.name" class="inline-flex flex-items-center flex-gap-4 text-nowrap height-24px padding-x-8 rounded-8 text-body-3 font-weight-500 bg-primary-light-1 text-primary-dark-1">
        {{ c.text }}
        <button type="button" class="inline-flex bg-transparent border-none padding-0 cursor-pointer text-primary-dark-1" :aria-label="'Remove filter: ' + c.text" @click="removeFilter(c.name)"><Icon name="close" :size="12" /></button>
      </span>
      <button type="button" class="bg-transparent border-none padding-0 cursor-pointer text-body-3 text-secondary hover-text-primary" @click="clearAll">Clear all</button>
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
        :label="t.label"
        :style="loading ? 'opacity: 0.6' : ''"
        @sort="onSort"
        @toggle="toggle"
        @toggle-all="toggleAll"
      >
        <template #empty>
          <div class="padding-32 text-center text-body-2 text-secondary">
            <template v-if="chips.length || search">Nothing matches. <button type="button" class="a bg-transparent border-none padding-0 cursor-pointer text-primary-1" @click="clearAll">Clear the search and filters</button></template>
            <template v-else>{{ t.label }} is empty.</template>
          </div>
        </template>
      </DataTable>
      <Pager :page="result.page" :per-page="result.per_page" :total="result.total" @page="setQuery({ p: $event > 1 ? String($event) : undefined })" />
    </template>
    <p v-else-if="loading" class="text-body-2 text-muted">Loading...</p>

    <dialog ref="filterDialog" closedby="any" class="dialog bg-raised rounded-8 padding-24 width-90-sm rounded-0-xs height-100-xs width-100-xs" style="width: 560px; max-height: 85vh">
      <form class="flex flex-column flex-gap-16" @submit.prevent="applyFilters">
        <div class="flex flex-items-center flex-justify-between">
          <div class="h5 font-weight-600 text-primary">Filters</div>
          <button type="button" class="button button-sm bg-transparent border-transparent text-muted padding-x-8" aria-label="Close" @click="filterDialog.close()"><Icon name="close" /></button>
        </div>
        <div v-for="c in filterable" :key="c.name">
          <label :for="'f-' + c.name" class="block text-body-3 font-weight-600 text-primary margin-bottom-4">{{ c.label }}</label>
          <FilterField :id="'f-' + c.name" :table="t.name" :column="c" v-model="draft[c.name]" />
        </div>
        <div class="flex flex-justify-end flex-gap-8 sticky bottom-0 bg-raised padding-top-8">
          <button type="button" class="button bg-surface border-subtle text-primary padding-x-16" @click="Object.keys(draft).forEach((k) => delete draft[k])">Reset</button>
          <button type="submit" class="button bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600 padding-x-16">Apply</button>
        </div>
      </form>
    </dialog>

    <dialog ref="bulkDialog" closedby="any" class="dialog bg-raised rounded-8 padding-24 width-90-sm" style="width: 460px">
      <form class="flex flex-column flex-gap-16" @submit.prevent="applyBulk">
        <div class="h5 font-weight-600 text-primary">Change {{ selected.size }} {{ selected.size === 1 ? 'row' : 'rows' }}</div>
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
        <div class="flex flex-justify-end flex-gap-8">
          <button type="button" class="button bg-surface border-subtle text-primary padding-x-16" @click="bulkDialog.close()">Cancel</button>
          <button type="submit" class="button bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600 padding-x-16">Change</button>
        </div>
      </form>
    </dialog>

    <ConfirmDialog ref="confirm" />
  </template>
</template>
