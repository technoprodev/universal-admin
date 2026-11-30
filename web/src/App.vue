<script setup>
import { computed, ref, watch, nextTick } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { state, picking, table } from './state.js'
import { pins, isPinned } from './pins.js'
import { api } from './api.js'
import Icon from './components/Icon.vue'
import DatabasePicker from './pages/DatabasePicker.vue'
import { theme, nextTheme, themeLabel } from './theme.js'

const route = useRoute()
const router = useRouter()
const nav = ref(null)
const toastEl = ref(null)
const navFilter = ref('')

const appName = computed(() => state.session?.app_name || 'Universal Admin')
// When people pick among several databases, the sidebar names the one open.
const database = computed(() => (state.session?.picks ? state.session.database : null))

// A long list of tables gets a quick filter at the top of the sidebar.
// Linking tables (customer_tags: two links and nothing else) are reached
// through the tables they link, so they wait behind a toggle; pinned and
// recent tables come first.
const showLinking = ref(false)
const allTables = computed(() => state.schema?.tables || [])
const linkingCount = computed(() => allTables.value.filter((t) => t.linking).length)
const tables = computed(() => {
  const q = navFilter.value.trim().toLowerCase()
  if (q) return allTables.value.filter((t) => t.label.toLowerCase().includes(q) || t.name.includes(q))
  return allTables.value.filter((t) => !t.linking || showLinking.value)
})
const shortcuts = computed(() => {
  if (navFilter.value.trim()) return []
  const pinned = pins.pinned.map(table).filter(Boolean)
  const recent = allTables.value.length > 8 ? pins.recent.filter((n) => !isPinned(n)).map(table).filter(Boolean) : []
  return [
    ['Pinned', pinned],
    ['Recent', recent],
  ].filter(([, list]) => list.length)
})
const views = computed(() => state.schema?.views || [])
const themeIcon = computed(() => ({ system: 'device', light: 'sun', dark: 'moon' })[theme.value])

function current(kind, name) {
  return route.path.startsWith(`/${kind}/${name}`) && (route.path.length === name.length + 3 || route.path[name.length + 3] === '/')
}

// On a phone the sidebar is a drawer: close it after picking a page.
watch(
  () => route.fullPath,
  () => {
    if (nav.value?.matches(':popover-open')) nav.value.hidePopover()
  },
)

let toastTimer
watch(
  () => state.toast.seq,
  async () => {
    await nextTick()
    const el = toastEl.value
    if (!el) return
    if (!el.matches(':popover-open')) el.showPopover()
    clearTimeout(toastTimer)
    toastTimer = setTimeout(() => el.matches(':popover-open') && el.hidePopover(), state.toast.kind === 'error' ? 8000 : 4000)
  },
)

async function logout() {
  await api.logout().catch(() => {})
  state.session.user = null
  state.schema = null
  router.push('/login')
}
</script>

<template>
  <router-view v-if="route.meta.bare" />
  <DatabasePicker v-else-if="picking()" />
  <div v-else class="flex bg-base" style="min-height: 100dvh">
    <aside id="nav" ref="nav" popover class="drawer bg-raised border-right border-subtle">
      <div class="flex flex-column" style="height: 100%">
        <div class="flex flex-items-center flex-gap-8 padding-x-16 padding-y-12 border-bottom border-subtle">
          <router-link to="/" class="a a-color-reset flex flex-items-center flex-gap-8 grow-1 min-width-0 text-primary">
            <span class="inline-flex flex-items-center flex-justify-center shrink-0 size-28px rounded-4 bg-primary-1 text-white font-weight-700 text-body-2" aria-hidden="true">{{ appName.slice(0, 1).toUpperCase() }}</span>
            <span class="font-weight-700 text-nowrap text-ellipsis">{{ appName }}</span>
          </router-link>
          <span class="hidden-md"><button type="button" class="tooltip tooltip-end inline-flex flex-items-center flex-justify-center size-32px rounded-4 bg-transparent border-transparent text-muted cursor-pointer hover-bg-surface hover-text-primary shrink-0" :aria-label="themeLabel[theme]" @click="nextTheme">
            <Icon :name="themeIcon" :size="18" />
            <span class="tip bg-raised text-primary border border-subtle shadow-2 text-body-3 font-weight-500 padding-x-8 padding-y-4 rounded-4 text-nowrap" aria-hidden="true">{{ themeLabel[theme] }}</span>
          </button></span>
        </div>
        <div v-if="database" class="flex flex-items-center flex-gap-8 padding-x-16 padding-y-8 border-bottom border-subtle text-body-3">
          <Icon name="database" :size="14" class="shrink-0 text-muted" />
          <span class="grow-1 min-width-0 text-primary font-weight-600 text-nowrap text-ellipsis" :title="database.name">{{ database.label }}</span>
          <a :href="state.session.root" class="a a-color-reset text-primary-1 shrink-0">Switch</a>
        </div>
        <div v-if="(state.schema?.tables.length || 0) > 8" class="padding-x-12 padding-top-12">
          <input v-model="navFilter" class="field field-sm" type="search" placeholder="Find a table" aria-label="Find a table">
        </div>
        <nav class="grow-1 overflow-y-auto padding-8" aria-label="Tables">
          <template v-for="[title, list] in shortcuts" :key="title">
            <div class="flex flex-justify-between text-body-4 font-weight-600 text-uppercase letter-spacing-1 text-muted padding-x-8 padding-y-8"><span>{{ title }}</span></div>
            <router-link
              v-for="t in list"
              :key="title + t.name"
              :to="`/t/${t.name}`"
              :aria-current="current('t', t.name) ? 'page' : null"
              :class="current('t', t.name) ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'text-secondary hover-bg-surface'"
              class="a a-color-reset flex flex-items-center flex-gap-8 padding-y-4 padding-x-8 rounded-4 text-body-2"
            >
              <Icon :name="title === 'Pinned' ? 'pin' : 'table'" :size="16" />
              <span class="grow-1 text-nowrap text-ellipsis">{{ t.label }}</span>
            </router-link>
          </template>
          <template v-if="views.length">
            <div class="flex flex-justify-between text-body-4 font-weight-600 text-uppercase letter-spacing-1 text-muted padding-x-8 padding-y-8"><span>Views</span><span>{{ views.length }}</span></div>
            <router-link
              v-for="v in views"
              :key="'v-' + v.name"
              :to="`/v/${v.name}`"
              :aria-current="current('v', v.name) ? 'page' : null"
              :class="current('v', v.name) ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'text-secondary hover-bg-surface'"
              class="a a-color-reset flex flex-items-center flex-gap-8 padding-y-4 padding-x-8 rounded-4 text-body-2"
            >
              <Icon name="view" :size="16" />
              <span class="grow-1 text-nowrap text-ellipsis">{{ v.label }}</span>
            </router-link>
          </template>
          <div class="flex flex-justify-between text-body-4 font-weight-600 text-uppercase letter-spacing-1 text-muted padding-x-8 padding-bottom-8" :class="views.length ? 'padding-top-16' : 'padding-top-4'"><span>Tables</span><span>{{ allTables.length }}</span></div>
          <router-link
            v-for="t in tables"
            :key="t.name"
            :to="`/t/${t.name}`"
            :aria-current="current('t', t.name) ? 'page' : null"
            :class="current('t', t.name) ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'text-secondary hover-bg-surface'"
            class="a a-color-reset flex flex-items-center flex-gap-8 padding-y-4 padding-x-8 rounded-4 text-body-2"
          >
            <Icon name="table" :size="16" />
            <span class="grow-1 text-nowrap text-ellipsis">{{ t.label }}</span>
          </router-link>
          <p v-if="!tables.length" class="text-body-3 text-muted padding-x-8 padding-y-8">No tables match.</p>
          <button v-if="linkingCount && !navFilter.trim()" type="button" class="a a-color-reset text-primary-1 bg-transparent border-none padding-x-8 padding-y-8 cursor-pointer text-body-3 text-left" @click="showLinking = !showLinking">
            {{ showLinking ? 'Hide linking tables' : `Show ${linkingCount} linking ${linkingCount === 1 ? 'table' : 'tables'}` }}
          </button>
        </nav>
        <div class="flex flex-column flex-gap-4 padding-8 border-top border-subtle">
          <router-link
            v-if="state.session?.query !== 'off'"
            to="/query"
            :aria-current="route.path === '/query' ? 'page' : null"
            :class="route.path === '/query' ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'text-secondary hover-bg-surface'"
            class="a a-color-reset flex flex-items-center flex-gap-8 padding-y-4 padding-x-8 rounded-4 text-body-2"
          >
            <Icon name="terminal" :size="16" /> Query
          </router-link>
          <router-link
            v-if="state.schema?.people"
            to="/people"
            :aria-current="route.path === '/people' ? 'page' : null"
            :class="route.path === '/people' ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'text-secondary hover-bg-surface'"
            class="a a-color-reset flex flex-items-center flex-gap-8 padding-y-4 padding-x-8 rounded-4 text-body-2"
          >
            <Icon name="people" :size="16" /> People
          </router-link>
          <router-link
            to="/setup"
            :aria-current="route.path === '/setup' ? 'page' : null"
            :class="route.path === '/setup' ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'text-secondary hover-bg-surface'"
            class="a a-color-reset flex flex-items-center flex-gap-8 padding-y-4 padding-x-8 rounded-4 text-body-2"
          >
            <Icon name="setup" :size="16" /> Setup
          </router-link>
          <div v-if="state.session?.user" class="flex flex-items-center flex-gap-8 padding-x-8 padding-y-4">
            <span class="grow-1 text-body-3 text-muted text-nowrap text-ellipsis">{{ state.session.user }}</span>
            <button type="button" class="inline-flex flex-items-center flex-gap-4 bg-transparent border-none padding-0 cursor-pointer text-body-3 text-secondary hover-text-primary" @click="logout">
              <Icon name="logout" :size="14" /> Log out
            </button>
          </div>
        </div>
      </div>
    </aside>

    <main class="grow-1 min-width-0">
      <!-- On a phone: the menu icon sits on the content's left edge (16px). -->
      <div class="hidden-md-greater sticky top-0 z-3 flex flex-items-center flex-gap-8 bg-raised border-bottom border-subtle padding-x-8 padding-y-8">
        <button type="button" popovertarget="nav" class="button button-sm bg-transparent border-transparent text-primary padding-x-8" aria-label="Open the menu">
          <Icon name="menu" />
        </button>
        <span class="grow-1 font-weight-700 text-primary text-nowrap text-ellipsis">{{ appName }}</span>
        <button type="button" class="tooltip tooltip-end inline-flex flex-items-center flex-justify-center size-32px rounded-4 bg-transparent border-transparent text-muted cursor-pointer hover-bg-surface hover-text-primary shrink-0" :aria-label="themeLabel[theme]" @click="nextTheme">
            <Icon :name="themeIcon" :size="18" />
            <span class="tip bg-raised text-primary border border-subtle shadow-2 text-body-3 font-weight-500 padding-x-8 padding-y-4 rounded-4 text-nowrap" aria-hidden="true">{{ themeLabel[theme] }}</span>
          </button>
      </div>
      <div class="padding-x-24 padding-y-20 padding-x-16-md padding-y-16-sm">
        <router-view :key="route.path" />
      </div>
    </main>
  </div>

  <div
    id="toast"
    ref="toastEl"
    popover="manual"
    role="status"
    class="toast flex flex-items-center flex-gap-12 rounded-8 shadow-3 padding-x-16 padding-y-12"
    :class="state.toast.kind === 'error' ? 'bg-red-1 text-white' : 'bg-inverse text-inverse'"
  >
    <span class="text-body-2 grow-1">{{ state.toast.text }}</span>
    <button type="button" popovertarget="toast" popovertargetaction="hide" class="button button-sm bg-transparent border-transparent padding-x-4" :class="state.toast.kind === 'error' ? 'text-white' : 'text-inverse'" aria-label="Close">
      <Icon name="close" :size="16" />
    </button>
  </div>
</template>
