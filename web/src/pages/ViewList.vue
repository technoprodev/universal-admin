<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api.js'
import { view, table } from '../state.js'
import { readSort, writeSort } from '../format.js'
import DataTable from '../components/DataTable.vue'
import ListSkeleton from '../components/ListSkeleton.vue'
import Pager from '../components/Pager.vue'
import Icon from '../components/Icon.vue'
import PageHeader from '../components/PageHeader.vue'
import { withFrom } from '../back.js'
import NotFound from './NotFound.vue'

// A list built from several tables, as the config's views describe.
const route = useRoute()
const router = useRouter()
const v = computed(() => view(route.params.view))
const base = computed(() => table(v.value?.table))
const search = computed(() => (typeof route.query.q === 'string' ? route.query.q : ''))
const sort = computed(() => readSort(route.query.s))
const page = computed(() => Math.max(1, Number(route.query.p) || 1))
const searchText = ref(search.value)
const result = ref(null)
const error = ref('')

const withOptions = (c) => ({ ...c, options: c.aggregate ? undefined : table(c.table)?.columns.find((x) => x.name === c.column)?.options })
const columns = computed(() => [...(v.value.group_by ? [v.value.group_by] : []), ...v.value.columns].map(withOptions))

function setQuery(patch) {
  const q = { ...route.query, ...patch }
  for (const k of Object.keys(q)) if (q[k] === undefined || q[k] === '') delete q[k]
  router.replace({ query: q })
}

async function load() {
  if (!v.value) return
  try {
    result.value = await api.viewList(v.value.name, { page: page.value, per_page: 50, sort: sort.value, search: search.value })
    error.value = ''
  } catch (e) {
    error.value = e.message
  }
}
// Another view starts empty: the last one's rows under this one's columns
// would be wrong for a moment.
watch(() => route.params.view, () => (result.value = null))
watch(() => [route.params.view, route.query], load, { immediate: true, deep: true })

let timer
watch(searchText, (s) => {
  clearTimeout(timer)
  timer = setTimeout(() => setQuery({ q: s.trim() || undefined, p: undefined }), 250)
})

// A row opens its record; in a grouped view, a group opens the table's
// list filtered to it.
function rowLink(row) {
  const g = v.value.group_by
  if (g) {
    const value = row.values[g.key]
    if (value === null && g.path.length) return null // "no city" isn't reachable through the links
    return { path: `/t/${v.value.table}`, query: { f: JSON.stringify({ [g.key]: [value] }) } }
  }
  return base.value?.primary_key && row.id !== undefined && row.id !== null ? withFrom(`/t/${base.value.name}/r/${encodeURIComponent(row.id)}`, route.fullPath) : null
}
</script>

<template>
  <NotFound v-if="!v" title="View not found" :detail="`There's no view called ${route.params.view} in the config.`" />
  <template v-else>
    <PageHeader :title="v.label">
      <template v-if="result">{{ result.total.toLocaleString() }} {{ result.total === 1 ? 'row' : 'rows' }} · </template><template v-else-if="!error"><span class="skeleton">00 rows</span> · </template>
      <template v-if="v.group_by">One row per {{ v.group_by.label.toLowerCase() }}, from <router-link :to="`/t/${v.table}`" class="a">{{ base?.label || v.table }}</router-link></template>
      <template v-else>Each row is one of <router-link :to="`/t/${v.table}`" class="a">{{ base?.label || v.table }}</router-link></template>
    </PageHeader>
    <div class="relative margin-bottom-12" data-searchbox>
      <span class="absolute top-0 bottom-0 left-0 flex flex-items-center flex-justify-center text-muted pointer-events-none" style="width: 32px"><Icon name="search" :size="16" /></span>
      <input v-model="searchText" class="field field-sm padding-left-32" type="search" :placeholder="'Search ' + v.label.toLowerCase()" :aria-label="'Search ' + v.label">
    </div>
    <div v-if="error" class="bg-red-light-1 text-red-dark-1 border border-subtle rounded-8 padding-x-16 padding-y-12 margin-bottom-12 text-body-2">{{ error }}</div>
    <template v-if="result">
      <DataTable :columns="columns" :rows="result.rows" :sort="sort" :row-link="rowLink" :primary-key="base?.primary_key" :label="v.label" @sort="setQuery({ s: writeSort($event), p: undefined })">
        <template #empty><div class="padding-32 text-center text-body-2 text-secondary">Nothing to show.</div></template>
      </DataTable>
      <Pager :page="result.page" :per-page="result.per_page" :total="result.total" @page="setQuery({ p: $event > 1 ? String($event) : undefined })" />
    </template>
    <ListSkeleton v-else-if="!error" :columns="columns" />
  </template>
</template>
