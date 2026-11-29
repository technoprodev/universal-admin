<template>
  <div>
    <!-- Header -->
    <div class="table-header">
      <h2>{{ tableDef.label || tableName }}</h2>
      <div class="header-actions">
        <button
          v-if="filterCols.length"
          @click="showFilters = !showFilters"
          class="btn btn-secondary"
          :class="{ 'btn-filter-active': hasActiveFilters }"
        >{{ hasActiveFilters ? 'Filters •' : 'Filters' }}</button>
        <router-link
          v-if="tableDef.permissions?.create"
          :to="`/table/${tableName}/new`"
          class="btn btn-primary"
        >+ New</router-link>
      </div>
    </div>

    <!-- Error -->
    <div v-if="error" class="error-box">{{ error }}</div>

    <!-- Bulk bar -->
    <div v-if="selectedIds.length && tableDef.bulk_updates" class="bulk-bar">
      <span>{{ selectedIds.length }} selected</span>
      <select v-model="bulkField">
        <option value="">Field…</option>
        <option v-for="(_, field) in tableDef.bulk_updates" :key="field" :value="field">
          {{ columns[field]?.label || field }}
        </option>
      </select>
      <select v-if="bulkField" v-model="bulkValue">
        <option value="">Value…</option>
        <option v-for="opt in bulkOptions" :key="opt.value" :value="opt.value">
          {{ opt.label }}
        </option>
      </select>
      <button @click="applyBulk" :disabled="!bulkField || bulkValue === ''" class="btn btn-primary">Apply</button>
      <button @click="clearSelection" class="btn btn-secondary">Clear</button>
    </div>

    <!-- Table -->
    <div class="table-wrap">
      <div v-if="loading" class="loading-row">Loading…</div>

      <table v-else>
        <thead>
          <tr>
            <th v-if="tableDef.bulk_updates" class="col-check">
              <input type="checkbox" :checked="allSelected" @change="toggleAll" />
            </th>
            <th
              v-for="col in visibleCols"
              :key="col.name"
              class="sortable"
              @click="setSort(col.name)"
            >
              {{ col.def.label || col.name }}
              <span v-if="sort.column === col.name" class="sort-icon">
                {{ sort.direction === 'asc' ? '↑' : '↓' }}
              </span>
            </th>
            <th class="col-actions">Actions</th>
          </tr>

          <!-- Filter row -->
          <tr v-if="showFilters" class="filter-row">
            <th v-if="tableDef.bulk_updates"></th>
            <th v-for="col in visibleCols" :key="col.name + '_f'">
              <template v-if="!col.def.readonly">
                <input
                  v-if="col.def.type === 'string' || col.def.type === 'text'"
                  type="text"
                  v-model="filters[col.name]"
                  @input="debouncedLoad"
                  placeholder="Search…"
                />

                <div v-else-if="col.def.type === 'int'" class="range-inputs">
                  <input type="number" v-model.number="filters[col.name].min" @input="debouncedLoad" placeholder="Min" />
                  <input type="number" v-model.number="filters[col.name].max" @input="debouncedLoad" placeholder="Max" />
                </div>

                <div v-else-if="col.def.type === 'date'" class="range-inputs">
                  <input type="date" v-model="filters[col.name].from" @change="load" />
                  <input type="date" v-model="filters[col.name].to"   @change="load" />
                </div>

                <select v-else-if="col.def.type === 'bool'" v-model="filters[col.name]" @change="load">
                  <option :value="null">Any</option>
                  <option :value="true">Yes</option>
                  <option :value="false">No</option>
                </select>

                <select
                  v-else-if="col.def.type === 'enum' || col.def.type === 'small_fk'"
                  multiple
                  v-model="filters[col.name]"
                  @change="load"
                >
                  <option v-for="opt in col.def.options" :key="opt.value" :value="opt.value">
                    {{ opt.label }}
                  </option>
                </select>

                <input
                  v-else-if="col.def.type === 'large_fk'"
                  type="number"
                  v-model.number="filters[col.name]"
                  @input="debouncedLoad"
                  placeholder="ID…"
                />
              </template>
            </th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in rows" :key="row[pk]">
            <td v-if="tableDef.bulk_updates" class="col-check">
              <input type="checkbox" :value="row[pk]" v-model="selectedIds" />
            </td>
            <td v-for="col in visibleCols" :key="col.name">{{ row[col.name] }}</td>
            <td class="col-actions">
              <router-link
                v-if="tableDef.permissions?.update"
                :to="`/table/${tableName}/${row[pk]}/edit`"
                class="action-link"
              >Edit</router-link>
              <button
                v-if="tableDef.permissions?.delete"
                @click="deleteRow(row[pk])"
                class="action-link danger"
              >Delete</button>
            </td>
          </tr>
          <tr v-if="!rows.length">
            <td :colspan="visibleCols.length + 2" class="empty-row">No records found.</td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Pagination -->
    <div class="pagination">
      <button @click="goPage(meta.page - 1)" :disabled="meta.page <= 1" class="btn btn-secondary">← Prev</button>
      <span>Page {{ meta.page }} of {{ meta.total_pages }}  ({{ meta.total }} total)</span>
      <button @click="goPage(meta.page + 1)" :disabled="meta.page >= meta.total_pages" class="btn btn-secondary">Next →</button>
      <select v-model.number="perPage" @change="resetAndLoad" class="per-page-select">
        <option :value="25">25 / page</option>
        <option :value="50">50 / page</option>
        <option :value="100">100 / page</option>
      </select>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, watch, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { call } from '../api.js'

const props = defineProps({ schema: Object })
const route  = useRoute()
const router = useRouter()

const tableName = computed(() => route.params.name)
const tableDef  = computed(() => props.schema?.[tableName.value] ?? {})
const columns   = computed(() => tableDef.value.columns ?? {})

// Primary key: first readonly column, fallback to 'id'
const pk = computed(() => {
  for (const [name, def] of Object.entries(columns.value)) {
    if (def.readonly) return name
  }
  return 'id'
})

const visibleCols = computed(() =>
  Object.entries(columns.value).map(([name, def]) => ({ name, def }))
)

const filterCols = computed(() =>
  Object.entries(columns.value)
    .filter(([, def]) => !def.readonly)
    .map(([name, def]) => ({ name, def }))
)

// ── State ──────────────────────────────────────────────────────────────────
const rows        = ref([])
const meta        = ref({ total: 0, page: 1, total_pages: 1 })
const loading     = ref(false)
const error       = ref(null)
const perPage     = ref(50)
const sort        = ref({ column: '', direction: 'asc' })
const filters     = ref({})
const showFilters = ref(false)

const selectedIds = ref([])
const bulkField   = ref('')
const bulkValue   = ref('')

// ── Filter active indicator ────────────────────────────────────────────────
const hasActiveFilters = computed(() => Object.keys(cleanFilters()).length > 0)

// ── Filter initialisation ──────────────────────────────────────────────────
function initFilters() {
  const f = {}
  for (const [name, def] of Object.entries(columns.value)) {
    if (def.readonly) continue
    if (def.type === 'int')  { f[name] = { min: null, max: null }; continue }
    if (def.type === 'date') { f[name] = { from: '', to: '' };     continue }
    if (def.type === 'enum' || def.type === 'small_fk') { f[name] = []; continue }
    if (def.type === 'bool') { f[name] = null; continue }
    f[name] = ''
  }
  filters.value = f
}

// ── Watchers ───────────────────────────────────────────────────────────────
watch(columns, () => {
  initFilters()
})

watch(tableName, () => {
  meta.value.page = 1
  sort.value = { column: '', direction: 'asc' }
  selectedIds.value = []
  showFilters.value = false
  initFilters()
  load()
})

onMounted(() => {
  initFilters()
  load()
})

// ── Load data ──────────────────────────────────────────────────────────────
async function load() {
  loading.value = true
  error.value   = null
  try {
    const params = {
      table:    tableName.value,
      page:     meta.value.page,
      per_page: perPage.value,
      filters:  cleanFilters(),
    }
    if (sort.value.column) params.sort = sort.value
    const res   = await call('list', params)
    rows.value  = res.data
    meta.value  = res.meta
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

function cleanFilters() {
  const out = {}
  for (const [key, val] of Object.entries(filters.value)) {
    if (val === null || val === '' || val === undefined) continue
    if (Array.isArray(val) && val.length === 0) continue
    if (val && typeof val === 'object' && !Array.isArray(val)) {
      const entries = Object.values(val).filter(v => v !== null && v !== '')
      if (!entries.length) continue
    }
    out[key] = val
  }
  return out
}

function resetAndLoad() {
  meta.value.page = 1
  load()
}

let debounceTimer = null
function debouncedLoad() {
  clearTimeout(debounceTimer)
  debounceTimer = setTimeout(() => { meta.value.page = 1; load() }, 300)
}

// ── Sort ───────────────────────────────────────────────────────────────────
function setSort(col) {
  if (sort.value.column === col) {
    sort.value.direction = sort.value.direction === 'asc' ? 'desc' : 'asc'
  } else {
    sort.value = { column: col, direction: 'asc' }
  }
  load()
}

// ── Pagination ─────────────────────────────────────────────────────────────
function goPage(n) {
  meta.value.page = n
  load()
}

// ── Bulk update ────────────────────────────────────────────────────────────
const allSelected = computed(() =>
  rows.value.length > 0 && rows.value.every(r => selectedIds.value.includes(r[pk.value]))
)

function toggleAll(e) {
  selectedIds.value = e.target.checked ? rows.value.map(r => r[pk.value]) : []
}

function clearSelection() {
  selectedIds.value = []
  bulkField.value   = ''
  bulkValue.value   = ''
}

const bulkOptions = computed(() => {
  if (!bulkField.value) return []
  const vals = tableDef.value.bulk_updates?.[bulkField.value]
  if (!vals) return []
  if (Array.isArray(vals)) {
    if (vals.length && typeof vals[0] === 'object') return vals
    return vals.map(v => ({ value: v, label: String(v) }))
  }
  return []
})

async function applyBulk() {
  try {
    await call('bulk_update', {
      table: tableName.value,
      ids:   selectedIds.value,
      field: bulkField.value,
      value: bulkValue.value,
    })
    clearSelection()
    load()
  } catch (e) {
    error.value = e.message
  }
}

// ── Delete ─────────────────────────────────────────────────────────────────
async function deleteRow(id) {
  if (!confirm('Delete this record?')) return
  try {
    await call('delete', { table: tableName.value, id })
    load()
  } catch (e) {
    error.value = e.message
  }
}
</script>

<style scoped>
h2 { font-size: 20px; font-weight: 600; }

.table-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 18px;
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.btn-filter-active {
  color: #2563eb;
  border-color: #93c5fd;
  background: #eff6ff;
}

/* Bulk bar */
.bulk-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  background: #eff6ff;
  border: 1px solid #bfdbfe;
  border-radius: 6px;
  margin-bottom: 12px;
  font-size: 13px;
  color: #1d4ed8;
}
.bulk-bar select { padding: 4px 8px; border: 1px solid #93c5fd; border-radius: 4px; font-size: 13px; }

/* Table */
.table-wrap { background: #fff; border: 1px solid #e5e7eb; border-radius: 8px; overflow: hidden; margin-bottom: 14px; }
table { width: 100%; border-collapse: collapse; }
th {
  text-align: left;
  padding: 10px 12px;
  background: #f9fafb;
  border-bottom: 2px solid #e5e7eb;
  font-size: 11px;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  color: #6b7280;
  white-space: nowrap;
}
th.sortable { cursor: pointer; user-select: none; }
th.sortable:hover { background: #f3f4f6; color: #374151; }
.sort-icon { margin-left: 3px; }
td { padding: 10px 12px; border-bottom: 1px solid #f3f4f6; font-size: 13px; }
tr:last-child td { border-bottom: none; }
tr:hover td { background: #fafafa; }

/* Filter row */
.filter-row th {
  padding: 6px 8px;
  background: #f0f5ff;
  border-bottom: 1px solid #dbeafe;
  font-weight: normal;
  text-transform: none;
  letter-spacing: 0;
  white-space: normal;
  cursor: default;
}
.filter-row th:hover { background: #f0f5ff; color: #6b7280; }
.filter-row input,
.filter-row select {
  width: 100%;
  padding: 4px 6px;
  border: 1px solid #d1d5db;
  border-radius: 4px;
  font-size: 12px;
  background: #fff;
}
.range-inputs { display: flex; flex-direction: column; gap: 3px; }
.range-inputs input { width: 100%; }

.col-check   { width: 36px; }
.col-actions { width: 110px; white-space: nowrap; }

.action-link {
  background: none;
  border: none;
  cursor: pointer;
  font-size: 12px;
  color: #3b82f6;
  padding: 2px 5px;
  text-decoration: none;
  font-weight: 500;
}
.action-link.danger { color: #ef4444; }
.action-link:hover { text-decoration: underline; }

.loading-row { padding: 40px; text-align: center; color: #9ca3af; }
.empty-row   { padding: 32px; text-align: center; color: #9ca3af; }

/* Pagination */
.pagination {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13px;
  color: #6b7280;
}
.per-page-select { margin-left: auto; padding: 5px 8px; border: 1px solid #d1d5db; border-radius: 4px; font-size: 13px; }
</style>
