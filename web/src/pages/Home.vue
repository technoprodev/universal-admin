<script setup>
import { computed, reactive, ref } from 'vue'
import { state } from '../state.js'
import { api } from '../api.js'
import { pins, isPinned } from '../pins.js'
import Icon from '../components/Icon.vue'
import PageHeader from '../components/PageHeader.vue'

// The start page: where you are (one line of facts), the tables you were
// last in, then every table with how many rows it has.
const tables = computed(() => state.schema.tables)
const byName = (name) => tables.value.find((t) => t.name === name)
const pinned = computed(() => pins.pinned.map(byName).filter(Boolean))
const recent = computed(() => pins.recent.filter((n) => !isPinned(n)).map(byName).filter(Boolean))

// Where you are: the engine comes from the setup, the rest from the session.
const setup = ref(null)
// null while it loads, false if it couldn't be read (the line then just
// leaves those facts out).
api.setup().then((s) => (setup.value = s), () => (setup.value = false))
const driverName = { sqlite: 'SQLite', mysql: 'MySQL', postgres: 'PostgreSQL' }
const login = computed(() => {
  const l = setup.value?.login
  if (!l) return ''
  if (l.mode === 'accounts') return `Logged in as ${l.account}`
  return l.mode === 'fixed' ? `No login: runs as ${l.account}` : 'No login'
})

// Row counts, a few tables at a time so a big database isn't hit all at
// once; a table that can't be counted just shows no number.
const rows = reactive({})
const queue = tables.value.map((t) => t.name)
async function next() {
  const name = queue.shift()
  if (!name) return
  try {
    rows[name] = (await api.list(name, { page: 1, per_page: 1 })).total
  } catch {
    rows[name] = null
  }
  return next()
}
for (let i = 0; i < 4; i++) next()

const rowWords = (n) => (n === undefined ? '000 rows' : n === null ? '' : `${n.toLocaleString()} ${n === 1 ? 'row' : 'rows'}`)
const plural = (n, one, many) => `${n.toLocaleString()} ${n === 1 ? one : many}`
</script>

<template>
  <div>
    <PageHeader :title="state.session.picks && state.session.database ? state.session.database.label : state.session.app_name">
      {{ plural(tables.length, 'table', 'tables') }}<template v-if="state.schema.views.length">, {{ plural(state.schema.views.length, 'view', 'views') }}</template>. Pick one to start.
    </PageHeader>

    <div class="flex flex-wrap flex-items-center flex-gap-x-24 flex-gap-y-4 bg-raised border border-subtle rounded-8 padding-x-16 padding-y-12 margin-bottom-24 text-body-2" data-overview>
      <span class="flex flex-items-center flex-gap-8 text-primary">
        <Icon name="database" :size="16" class="text-muted shrink-0" />
        <span><template v-if="setup !== false"><span :class="{ skeleton: !setup }">{{ setup ? driverName[setup.database.driver] : 'PostgreSQL' }}</span> · </template>{{ state.session.database?.label || setup?.database.name }}</span>
      </span>
      <span v-if="setup !== false" class="text-secondary" :class="{ skeleton: !setup }">{{ login || 'No login: runs as someone' }}</span>
      <span class="text-secondary">Query page: {{ { read: 'read-only', write: 'can change data', off: 'off' }[state.session.query] }}</span>
      <router-link to="/setup" class="a margin-left-auto">See the setup</router-link>
    </div>

    <template v-for="[title, list, icon] in [['Pinned', pinned, 'pin'], ['Recent', recent, 'table']]" :key="title">
      <template v-if="list.length">
        <h2 class="text-body-1 font-weight-700 text-primary margin-bottom-8">{{ title }}</h2>
        <div class="flex flex-wrap flex-gutter-12 margin-bottom-12">
          <div v-for="t in list" :key="t.name" class="width-1-3 width-50-md width-100-xs">
            <router-link :to="`/t/${t.name}`" class="a a-color-reset flex flex-items-center flex-gap-12 bg-raised border border-subtle rounded-8 padding-x-16 padding-y-12 hover-bg-surface">
              <Icon :name="icon" :size="16" class="text-muted shrink-0" />
              <span class="grow-1 min-width-0 font-weight-600 text-primary text-ellipsis">{{ t.label }}</span>
              <span class="shrink-0 text-body-2 text-muted" :class="{ skeleton: rows[t.name] === undefined }">{{ rowWords(rows[t.name]) }}</span>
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
          <span class="shrink-0 text-body-2 text-muted">{{ v.group_by ? `${v.table} by ${v.group_by.label.toLowerCase()}` : `View of ${v.table}` }}</span>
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
          <span class="shrink-0 text-body-2 text-secondary" :class="{ skeleton: rows[t.name] === undefined }">{{ rowWords(rows[t.name]) }}</span>
        </router-link>
      </div>
    </template>
    <p v-else class="text-body-2 text-secondary">The database has no tables yet, or the config hides them all.</p>
  </div>
</template>
