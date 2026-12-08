<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { withFrom } from '../back.js'
import { state } from '../state.js'
import { api } from '../api.js'
import { pins, isPinned } from '../pins.js'
import { rowsWords, driverName } from '../format.js'
import Icon from '../components/Icon.vue'
import PageHeader from '../components/PageHeader.vue'

// The start page: where you are (one line of facts), the tables you were
// last in, then every table with how many rows it has.
const tables = computed(() => state.schema.tables)
const byName = (name) => tables.value.find((t) => t.name === name)
const pinned = computed(() => pins.pinned.map(byName).filter(Boolean))
const recent = computed(() => pins.recent.filter((n) => !isPinned(n)).map(byName).filter(Boolean))

// Where you are: the engine and its version come from the setup, the rest
// from the session. What the admin does is the setup page's to say.
const setup = ref(null)
// null while it loads, false if it couldn't be read (the line then just
// leaves those facts out).
api.setup().then((s) => (setup.value = s), () => (setup.value = false))
const login = computed(() => {
  const l = setup.value?.login
  if (!l) return ''
  if (l.mode === 'accounts') return `Logged in as ${l.account}`
  return l.mode === 'fixed' ? `No login: runs as ${l.account}` : 'No login'
})

// Row counts: exact on small tables, the database's estimate on big ones,
// so the page is quick on millions of rows.
const stats = ref(null) // null while loading, false if it couldn't be read
api.stats().then((r) => (stats.value = r.tables), () => (stats.value = false))
const rowWords = (name) => (stats.value ? rowsWords(stats.value[name]) : '000 rows')
const plural = (n, one, many) => `${n.toLocaleString()} ${n === 1 ? one : many}`

// Search across every table: the first matches of each, as you type.
const route = useRoute()
const router = useRouter()
// The search is in the address (?q=), so a result's back link finds it again.
const searchText = ref(typeof route.query.q === 'string' ? route.query.q : '')
const results = ref(null) // null: not searching; [] once answered
const searching = ref(false)
let searchTimer
let searchSeq = 0
watch(searchText, (v) => {
  clearTimeout(searchTimer)
  const q = v.trim()
  if ((route.query.q || '') !== q) router.replace({ query: q ? { q } : {} })
  if (!q) {
    results.value = null
    searching.value = false
    return
  }
  searching.value = true
  searchTimer = setTimeout(async () => {
    const mine = ++searchSeq
    try {
      const r = (await api.search(q)).results
      if (mine === searchSeq) results.value = r
    } catch {
      if (mine === searchSeq) results.value = []
    } finally {
      if (mine === searchSeq) searching.value = false
    }
  }, 300)
}, { immediate: true }) // a search in the address runs on arrival too
const tableLabel = (name) => byName(name)?.label || name
</script>

<template>
  <div>
    <PageHeader :title="state.session.picks && state.session.database ? state.session.database.label : state.session.app_name">
      {{ plural(tables.length, 'table', 'tables') }}<template v-if="state.schema.views.length">, {{ plural(state.schema.views.length, 'view', 'views') }}</template>. Pick one to start.
    </PageHeader>

    <!-- Two lines, each with its own link: the database and the setup, you
         and the people page (for accounts that may manage others). -->
    <div class="bg-raised border border-subtle rounded-8 padding-x-16 margin-bottom-24 text-body-2" data-overview>
      <div class="flex flex-items-center flex-gap-8 padding-y-12">
        <Icon name="database" :size="16" class="text-muted shrink-0" />
        <!-- The database's own name: its label is the page's title already. -->
        <span v-if="setup !== false" class="grow-1 min-width-0 text-primary text-ellipsis" :class="{ skeleton: !setup }">{{ setup ? [[driverName[setup.database.driver], setup.database.version].filter(Boolean).join(' '), setup.database.name].join(' · ') : 'PostgreSQL 16 · shop' }}</span>
        <span v-else class="grow-1 min-width-0 text-primary text-ellipsis">{{ state.session.database?.label }}</span>
        <router-link to="/setup" class="a shrink-0">View setup</router-link>
      </div>
      <div v-if="setup !== false" class="flex flex-items-center flex-gap-8 padding-y-12 border-top border-subtle">
        <Icon name="user" :size="16" class="text-muted shrink-0" />
        <span class="grow-1 min-width-0 text-secondary text-ellipsis" :class="{ skeleton: !setup }">{{ login || 'Logged in as someone' }}</span>
        <router-link v-if="state.schema?.people" to="/people" class="a shrink-0">Manage people</router-link>
      </div>
      <div class="flex flex-items-center flex-gap-8 padding-y-12 border-top border-subtle">
        <Icon name="spark" :size="16" class="text-muted shrink-0" />
        <span class="grow-1 min-width-0 text-secondary text-ellipsis">Give an AI the table names, or let it read, read-only</span>
        <router-link to="/ai" class="a shrink-0">Use with AI</router-link>
      </div>
    </div>

    <div class="relative margin-bottom-24">
      <span class="absolute top-0 bottom-0 left-0 flex flex-items-center flex-justify-center text-muted pointer-events-none" style="width: 40px"><Icon name="search" :size="18" /></span>
      <input v-model="searchText" class="field padding-left-40" type="search" placeholder="Search every table" aria-label="Search every table">
    </div>

    <!-- Searching: the matches of each table instead of the lists below. -->
    <section v-if="searchText.trim()" aria-live="polite">
      <div v-if="searching && !results" class="skeleton bg-raised border border-subtle rounded-8" aria-busy="true" inert>
        <div v-for="i in 3" :key="i" class="padding-x-16 padding-y-12" :class="{ 'border-top border-subtle': i > 1 }"><span>A matching row of a table</span></div>
      </div>
      <p v-else-if="results && !results.length" class="text-body-2 text-secondary">Nothing matches "{{ searchText.trim() }}" in any table.</p>
      <template v-else-if="results">
        <div v-for="hit in results" :key="hit.table" class="margin-bottom-20">
          <div class="flex flex-items-center flex-gap-8 margin-bottom-8">
            <h2 class="grow-1 text-body-1 font-weight-700 text-primary">{{ tableLabel(hit.table) }}</h2>
            <router-link v-if="hit.more" :to="{ path: `/t/${hit.table}`, query: { q: searchText.trim() } }" class="a text-body-2">See all matches</router-link>
          </div>
          <div class="bg-raised border border-subtle rounded-8 overflow-hidden">
            <router-link v-for="(r, i) in hit.rows" :key="String(r.value)" :to="withFrom(`/t/${hit.table}/r/${encodeURIComponent(r.value)}`, route.fullPath)" class="a a-color-reset flex flex-items-center flex-gap-12 padding-x-16 padding-y-12 hover-bg-surface" :class="{ 'border-top border-subtle': i }">
              <span class="grow-1 min-width-0">
                <span class="block text-primary text-ellipsis">{{ r.label }}</span>
                <span v-if="r.match" class="block text-body-2 text-muted text-ellipsis">{{ r.match }}</span>
              </span>
              <span class="shrink-0 text-body-2 text-muted">#{{ r.value }}</span>
            </router-link>
          </div>
        </div>
      </template>
    </section>

    <template v-else>
      <template v-for="[title, list, icon] in [['Pinned', pinned, 'pin'], ['Recent', recent, 'table']]" :key="title">
        <template v-if="list.length">
          <h2 class="text-body-1 font-weight-700 text-primary margin-bottom-8">{{ title }}</h2>
          <div class="flex flex-wrap flex-gutter-12 margin-bottom-12">
            <div v-for="t in list" :key="t.name" class="width-1-3 width-50-md width-100-xs">
              <router-link :to="`/t/${t.name}`" class="a a-color-reset flex flex-items-center flex-gap-12 bg-raised border border-subtle rounded-8 padding-x-16 padding-y-12 hover-bg-surface">
                <Icon :name="icon" :size="16" class="text-muted shrink-0" />
                <span class="grow-1 min-width-0 font-weight-600 text-primary text-ellipsis">{{ t.label }}</span>
                <span class="shrink-0 text-body-2 text-muted" :class="{ skeleton: stats === null }">{{ rowWords(t.name) }}</span>
              </router-link>
            </div>
          </div>
        </template>
      </template>

      <template v-if="state.schema.views.length">
        <h2 class="text-body-1 font-weight-700 text-primary margin-bottom-8">Views</h2>
        <div class="bg-raised border border-subtle rounded-8 overflow-hidden margin-bottom-24">
          <router-link v-for="(v, i) in state.schema.views" :key="v.name" :to="`/v/${v.name}`" class="a a-color-reset flex flex-items-center flex-gap-12 padding-x-16 padding-y-12 hover-bg-surface" :class="{ 'border-top border-subtle': i }">
            <Icon name="view" :size="16" class="text-muted shrink-0" />
            <span class="grow-1 min-width-0 font-weight-600 text-primary text-ellipsis">{{ v.label }}</span>
            <span class="shrink-0 text-body-2 text-muted">{{ v.group_by ? `${tableLabel(v.table)} by ${v.group_by.label.toLowerCase()}` : `From ${tableLabel(v.table)}` }}</span>
          </router-link>
        </div>
      </template>

      <template v-if="tables.length">
        <h2 class="text-body-1 font-weight-700 text-primary margin-bottom-8">All tables</h2>
        <div class="bg-raised border border-subtle rounded-8 overflow-hidden">
          <router-link v-for="(t, i) in tables" :key="t.name" :to="`/t/${t.name}`" class="a a-color-reset flex flex-items-center flex-gap-12 padding-x-16 padding-y-12 hover-bg-surface" :class="{ 'border-top border-subtle': i }">
            <Icon name="table" :size="16" class="text-muted shrink-0" />
            <span class="grow-1 min-width-0">
              <span class="block font-weight-600 text-primary text-ellipsis">{{ t.label }}</span>
              <span class="block text-body-2 text-muted text-ellipsis">{{ plural(t.columns.length, 'column', 'columns') }}<template v-if="t.related.length"> · linked to {{ t.related.length }}</template></span>
            </span>
            <span class="shrink-0 text-body-2 text-secondary" :class="{ skeleton: stats === null }">{{ rowWords(t.name) }}</span>
          </router-link>
        </div>
      </template>
      <p v-else class="text-body-2 text-secondary">The database has no tables yet, or the config hides them all.</p>
    </template>
  </div>
</template>
