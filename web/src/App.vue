<script setup>
import { computed, ref, watch, nextTick } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { state, picking, table } from './state.js'
import { downloading } from './download.js'
import { pins, isPinned } from './pins.js'
import { api } from './api.js'
import Icon from './components/Icon.vue'
import DatabasePicker from './pages/DatabasePicker.vue'
import { theme } from './theme.js'
import { appearance } from './appearance.js'
import AppearancePanel from './components/AppearancePanel.vue'

const route = useRoute()
const router = useRouter()
const nav = ref(null)
const toastEl = ref(null)
const navFilter = ref('')
const appearancePanel = ref(null)

// Until the session answers, the name the server wrote into the page.
const pageName = document.querySelector('meta[name=application-name]')?.content || 'Universal Admin'
const appName = computed(() => state.session?.app_name || pageName)
// When people pick among several databases, the sidebar names the one open.
const database = computed(() => (state.session?.picks ? state.session.database : null))
// The way back to the list of databases this account may open (asked
// once): "Switch" when there's more than one, "Databases" when there's
// only this one, so the link doesn't promise a choice that isn't there.
const databaseCount = ref(0)
watch(
  database,
  (d) => {
    if (d && !databaseCount.value) api.databases().then((r) => (databaseCount.value = r.databases.length), () => {})
  },
  { immediate: true },
)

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
const themeIcon = computed(() => ({ system: 'device', light: 'sun', dark: 'moon', midnight: 'midnight' })[theme.value])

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
    // A busy message (a download being prepared) stays until the next one.
    if (state.toast.kind === 'busy') return
    toastTimer = setTimeout(() => el.matches(':popover-open') && el.hidePopover(), state.toast.kind === 'error' || state.toast.action ? 8000 : 4000)
  },
)

// The seconds a download has been preparing, for its message.
const now = ref(Date.now())
setInterval(() => downloading.name && (now.value = Date.now()), 1000)
const busySeconds = computed(() => Math.max(0, Math.round((now.value - downloading.since) / 1000)))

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
  <div v-else class="flex bg-base min-height-100v">
    <aside id="nav" ref="nav" popover class="drawer bg-raised border-right border-subtle">
      <div class="flex flex-column height-100">
        <div class="flex flex-items-center flex-gap-8 padding-x-16 padding-y-12 border-bottom border-subtle">
          <router-link to="/" class="a a-color-reset flex flex-items-center flex-gap-8 grow-1 min-width-0 text-primary">
            <span class="inline-flex flex-items-center flex-justify-center shrink-0 size-28px rounded-4 bg-primary-1 text-white font-weight-700 text-body-2" aria-hidden="true">{{ appName.slice(0, 1).toUpperCase() }}</span>
            <span class="font-weight-700 text-nowrap text-ellipsis">{{ appName }}</span>
          </router-link>
          <span class="hidden-md"><button type="button" class="tooltip tooltip-end inline-flex flex-items-center flex-justify-center size-32px rounded-4 bg-transparent border-transparent text-muted cursor-pointer hover-bg-surface hover-text-primary shrink-0" aria-label="Appearance" @click="appearancePanel.open()">
            <Icon :name="themeIcon" :size="18" />
            <span class="tip bg-raised text-primary border border-subtle shadow-2 text-body-3 font-weight-500 padding-x-8 padding-y-4 rounded-4 text-nowrap" aria-hidden="true">Appearance</span>
          </button></span>
        </div>
        <div v-if="database" class="flex flex-items-center flex-gap-8 padding-x-16 padding-y-8 border-bottom border-subtle text-body-3">
          <Icon name="database" :size="14" class="shrink-0 text-muted" />
          <span class="grow-1 min-width-0 text-primary font-weight-600 text-nowrap text-ellipsis" :title="database.name">{{ database.label }}</span>
          <a v-if="databaseCount" :href="state.session.root" class="a a-color-reset text-primary-1 shrink-0">{{ databaseCount > 1 ? 'Switch' : 'Databases' }}</a>
        </div>
        <div v-if="(state.schema?.tables.length || 0) > 8" class="padding-x-12 padding-top-12">
          <input v-model="navFilter" class="field field-sm" type="search" placeholder="Find a table" aria-label="Find a table">
        </div>
        <nav class="grow-1 overflow-y-auto padding-8" aria-label="Tables">
          <!-- Each group after the first gets room above its heading. -->
          <template v-for="([title, list], g) in shortcuts" :key="title">
            <div class="flex flex-justify-between text-body-4 font-weight-600 text-uppercase letter-spacing-1 text-muted padding-x-8 padding-bottom-8" :class="g ? 'padding-top-16' : 'padding-top-4'"><span>{{ title }}</span></div>
            <router-link
              v-for="t in list"
              :key="title + t.name"
              :to="`/t/${t.name}`"
              :aria-current="current('t', t.name) ? 'page' : null"
              :class="current('t', t.name) ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'text-secondary hover-bg-surface'"
              class="a a-color-reset flex flex-items-center flex-gap-8 padding-y-4 padding-x-8 rounded-4 text-body-2"
            >
              <Icon :name="title === 'Pinned' ? 'pin' : 'table'" :size="16" />
              <span class="grow-1 min-width-0 text-nowrap text-ellipsis">{{ t.label }}</span>
            </router-link>
          </template>
          <template v-if="views.length">
            <div class="flex flex-justify-between text-body-4 font-weight-600 text-uppercase letter-spacing-1 text-muted padding-x-8 padding-bottom-8" :class="shortcuts.length ? 'padding-top-16' : 'padding-top-4'"><span>Views</span><span>{{ views.length }}</span></div>
            <router-link
              v-for="v in views"
              :key="'v-' + v.name"
              :to="`/v/${v.name}`"
              :aria-current="current('v', v.name) ? 'page' : null"
              :class="current('v', v.name) ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'text-secondary hover-bg-surface'"
              class="a a-color-reset flex flex-items-center flex-gap-8 padding-y-4 padding-x-8 rounded-4 text-body-2"
            >
              <Icon name="view" :size="16" />
              <span class="grow-1 min-width-0 text-nowrap text-ellipsis">{{ v.label }}</span>
            </router-link>
          </template>
          <div class="flex flex-justify-between text-body-4 font-weight-600 text-uppercase letter-spacing-1 text-muted padding-x-8 padding-bottom-8" :class="views.length || shortcuts.length ? 'padding-top-16' : 'padding-top-4'"><span>Tables</span><span v-if="state.schema">{{ allTables.length }}</span></div>
          <!-- Before the tables arrive: their shape, not "No tables match". -->
          <div v-if="!state.schema" class="skeleton" aria-busy="true" inert>
            <div v-for="w in ['Activity', 'Customers list', 'Orders', 'Product items', 'Teams']" :key="w" class="flex flex-items-center flex-gap-8 padding-y-4 padding-x-8 text-body-2">
              <span class="size-16px rounded-4"></span><span>{{ w }}</span>
            </div>
          </div>
          <router-link
            v-for="t in tables"
            :key="t.name"
            :to="`/t/${t.name}`"
            :aria-current="current('t', t.name) ? 'page' : null"
            :class="current('t', t.name) ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'text-secondary hover-bg-surface'"
            class="a a-color-reset flex flex-items-center flex-gap-8 padding-y-4 padding-x-8 rounded-4 text-body-2"
          >
            <Icon name="table" :size="16" />
            <span class="grow-1 min-width-0 text-nowrap text-ellipsis">{{ t.label }}</span>
            <Icon v-if="t.hidden_by_default" name="eye-off" :size="12" class="text-muted shrink-0" title="Hidden by default: dev mode shows it" aria-label="hidden by default" />
          </router-link>
          <p v-if="state.schema && !tables.length" class="text-body-3 text-muted padding-x-8 padding-y-8">No tables match.</p>
          <button v-if="linkingCount && !navFilter.trim()" type="button" class="a a-color-reset text-primary-1 padding-x-8 padding-y-8 text-body-3 text-left" @click="showLinking = !showLinking">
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
            to="/diagram"
            :aria-current="route.path === '/diagram' ? 'page' : null"
            :class="route.path === '/diagram' ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'text-secondary hover-bg-surface'"
            class="a a-color-reset flex flex-items-center flex-gap-8 padding-y-4 padding-x-8 rounded-4 text-body-2"
          >
            <Icon name="diagram" :size="16" /> Diagram
          </router-link>
          <router-link
            to="/ai"
            :aria-current="route.path === '/ai' ? 'page' : null"
            :class="route.path === '/ai' ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'text-secondary hover-bg-surface'"
            class="a a-color-reset flex flex-items-center flex-gap-8 padding-y-4 padding-x-8 rounded-4 text-body-2"
          >
            <Icon name="spark" :size="16" /> Use with AI
          </router-link>
          <router-link
            v-if="state.schema?.people"
            to="/people"
            :aria-current="route.path === '/people' ? 'page' : null"
            :class="route.path === '/people' ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'text-secondary hover-bg-surface'"
            class="a a-color-reset flex flex-items-center flex-gap-8 padding-y-4 padding-x-8 rounded-4 text-body-2"
          >
            <Icon name="people" :size="16" /> Manage people
          </router-link>
          <router-link
            to="/setup"
            :aria-current="route.path === '/setup' ? 'page' : null"
            :class="route.path === '/setup' ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'text-secondary hover-bg-surface'"
            class="a a-color-reset flex flex-items-center flex-gap-8 padding-y-4 padding-x-8 rounded-4 text-body-2"
          >
            <Icon name="setup" :size="16" /> Setup
          </router-link>
          <!-- One card at the foot: who's logged in (or that nobody logs in),
               dev mode, and the version for whoever reports a problem, with
               Log out. The circle spans the letters of the two lines beside it
               (their ink, not their line boxes), with 2px to spare each way: 36px,
               1px low. -->
          <div class="flex flex-items-center flex-gap-12 margin-top-4 padding-8 rounded-8 bg-surface">
            <span class="inline-flex flex-items-center flex-justify-center shrink-0 bg-primary-light-1 text-primary-1" style="width: 36px; height: 36px; margin-top: 2px; border-radius: 50%" aria-hidden="true"><Icon name="user" :size="20" /></span>
            <div class="grow-1 min-width-0">
              <div class="flex flex-items-center flex-gap-8 min-width-0">
                <span class="text-body-2 font-weight-600 text-primary text-nowrap text-ellipsis">{{ state.session?.user || 'No login' }}</span>
                <span v-if="state.session?.dev" class="shrink-0 padding-x-4 rounded-4 bg-amber-light-1 text-amber-dark-1 text-body-4 font-weight-700" title="Dev mode: everything the guesses hide is shown, every change is allowed, and only this machine can open it">DEV</span>
              </div>
              <a href="https://universaladmin.dev/" target="_blank" rel="noopener" class="a a-color-reset block margin-top-4 text-body-3 text-muted hover-text-primary text-nowrap text-ellipsis">Universal Admin {{ state.session?.version && state.session.version !== 'dev' ? 'v' + state.session.version : state.session?.version || '' }}</a>
            </div>
            <button v-if="state.session?.user" type="button" class="inline-flex flex-items-center flex-justify-center shrink-0 size-32px rounded-4 bg-transparent border-none cursor-pointer text-secondary hover-bg-raised hover-text-primary" aria-label="Log out" title="Log out" @click="logout">
              <Icon name="logout" :size="18" />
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
        <!-- The name goes home, as in most apps. -->
        <router-link to="/" class="a a-color-reset grow-1 min-width-0 font-weight-700 text-primary text-nowrap text-ellipsis">{{ appName }}</router-link>
        <button type="button" class="tooltip tooltip-end inline-flex flex-items-center flex-justify-center size-32px rounded-4 bg-transparent border-transparent text-muted cursor-pointer hover-bg-surface hover-text-primary shrink-0" aria-label="Appearance" @click="appearancePanel.open()">
            <Icon :name="themeIcon" :size="18" />
            <span class="tip bg-raised text-primary border border-subtle shadow-2 text-body-3 font-weight-500 padding-x-8 padding-y-4 rounded-4 text-nowrap" aria-hidden="true">Appearance</span>
          </button>
      </div>
      <!-- 48px at the sides on a wide screen, less as it narrows; room above
           every page. A reading page (meta.page) is a centred column. -->
      <div class="padding-x-48 padding-x-24-lg padding-x-16-md padding-y-20 padding-y-16-sm">
        <div class="padding-top-16">
          <div v-if="route.meta.page" class="margin-x-auto" :style="appearance.width === 'full' ? null : 'max-width: 960px'">
            <router-view :key="route.path" />
          </div>
          <router-view v-else :key="route.path" />
        </div>
      </div>
    </main>
  </div>

  <AppearancePanel ref="appearancePanel" />

  <div
    id="toast"
    ref="toastEl"
    popover="manual"
    role="status"
    class="toast flex flex-items-center flex-gap-12 bg-raised border border-subtle rounded-8 shadow-3 padding-left-16 padding-right-8 padding-y-8 text-primary"
  >
    <span class="inline-flex shrink-0" :class="state.toast.kind === 'error' ? 'text-red-1' : 'text-primary-1'">
      <Icon :name="state.toast.kind === 'error' ? 'alert' : state.toast.kind === 'done' ? 'check' : state.toast.kind === 'busy' ? 'download' : 'info'" :size="18" />
    </span>
    <span class="text-body-2 grow-1">{{ state.toast.text }}<template v-if="state.toast.kind === 'busy' && downloading.name">... {{ busySeconds }} s</template></span>
    <button v-if="state.toast.action" type="button" popovertarget="toast" popovertargetaction="hide" class="a padding-x-4 text-body-2 font-weight-600" @click="state.toast.action.run()">{{ state.toast.action.label }}</button>
    <button type="button" popovertarget="toast" popovertargetaction="hide" class="button button-sm bg-transparent border-transparent text-muted hover-text-primary padding-x-4" aria-label="Close">
      <Icon name="close" :size="16" />
    </button>
  </div>
</template>
