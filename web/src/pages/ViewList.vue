<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api.js'
import { view, table } from '../state.js'
import { readSort, writeSort } from '../format.js'
import DataTable from '../components/DataTable.vue'
import Pager from '../components/Pager.vue'
import Icon from '../components/Icon.vue'

// A list built from several tables, as the config's views describe.
const route = useRoute()
const router = useRouter()
const v = computed(() => view(route.params.view))
const base = computed(() => table(v.value?.base))
const search = computed(() => (typeof route.query.q === 'string' ? route.query.q : ''))
const sort = computed(() => readSort(route.query.s))
const page = computed(() => Math.max(1, Number(route.query.p) || 1))
const searchText = ref(search.value)
const result = ref(null)
const error = ref('')

const columns = computed(() => v.value.columns.map((c) => ({ ...c, key: c.key, options: table(c.table)?.columns.find((x) => x.name === c.column)?.options })))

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
watch(() => [route.params.view, route.query], load, { immediate: true, deep: true })

let timer
watch(searchText, (s) => {
  clearTimeout(timer)
  timer = setTimeout(() => setQuery({ q: s.trim() || undefined, p: undefined }), 250)
})

const rowLink = (row) => (base.value?.primary_key && row.id !== undefined && row.id !== null ? `/t/${base.value.name}/r/${encodeURIComponent(row.id)}` : null)
</script>

<template>
  <p v-if="!v" class="text-body-2 text-secondary">There's no view called "{{ route.params.view }}". <router-link to="/" class="a">Back to the start</router-link></p>
  <template v-else>
    <div class="margin-bottom-16">
      <h1 class="h5 font-weight-700 text-primary">{{ v.label }}</h1>
      <p class="text-body-3 text-muted">
        <template v-if="result">{{ result.total.toLocaleString() }} {{ result.total === 1 ? 'row' : 'rows' }} · </template>
        Each row is one of <router-link :to="`/t/${v.base}`" class="a">{{ base?.label || v.base }}</router-link>
      </p>
    </div>
    <div class="relative margin-bottom-12" style="max-width: 360px">
      <span class="absolute top-0 bottom-0 left-0 flex flex-items-center flex-justify-center text-muted" style="width: 32px; pointer-events: none"><Icon name="search" :size="16" /></span>
      <input v-model="searchText" class="field field-sm padding-left-32" type="search" :placeholder="'Search ' + v.label.toLowerCase()" :aria-label="'Search ' + v.label">
    </div>
    <div v-if="error" class="bg-red-light-1 text-red-dark-1 border border-subtle rounded-8 padding-x-16 padding-y-12 margin-bottom-12 text-body-2">{{ error }}</div>
    <template v-if="result">
      <DataTable :columns="columns" :rows="result.rows" :sort="sort" :row-link="rowLink" :primary-key="base?.primary_key" :label="v.label" @sort="setQuery({ s: writeSort($event), p: undefined })">
        <template #empty><div class="padding-32 text-center text-body-2 text-secondary">Nothing to show.</div></template>
      </DataTable>
      <Pager :page="result.page" :per-page="result.per_page" :total="result.total" @page="setQuery({ p: $event > 1 ? String($event) : undefined })" />
    </template>
  </template>
</template>
