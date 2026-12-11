import { createRouter, createWebHistory } from 'vue-router'
import { state, loadSession, loadSchema, needsLogin, picking } from './state.js'
import { visited } from './pins.js'
import Login from './pages/Login.vue'
import Home from './pages/Home.vue'
import TableList from './pages/TableList.vue'
import Record from './pages/Record.vue'
import ViewList from './pages/ViewList.vue'
import Setup from './pages/Setup.vue'
import NotFound from './pages/NotFound.vue'
import Query from './pages/Query.vue'
import People from './pages/People.vue'
import AI from './pages/AI.vue'
import Diagram from './pages/Diagram.vue'
import Structure from './pages/Structure.vue'

// Clean paths (/t/customers): the server answers any page path with the app.
// The base comes from <base href>, which the server sets from base_path, so
// the app also works behind a proxy at a sub-path.
const base = new URL(document.baseURI).pathname

// meta.page: a reading page (not a wide list), kept to a centred column
// with room above it; the layout for it lives in App.vue, once.
export const router = createRouter({
  history: createWebHistory(base),
  routes: [
    { path: '/', component: Home, meta: { page: true } },
    { path: '/login', component: Login, meta: { bare: true } },
    { path: '/t/:table', component: TableList },
    { path: '/t/:table/structure', component: Structure, meta: { page: true }, props: true },
    { path: '/t/:table/new', component: Record, meta: { page: true }, props: (r) => ({ table: r.params.table, id: null }) },
    { path: '/t/:table/r/:id', component: Record, meta: { page: true }, props: (r) => ({ table: r.params.table, id: r.params.id }) },
    { path: '/v/:view', component: ViewList },
    { path: '/setup', component: Setup, meta: { page: true } },
    { path: '/query', component: Query },
    { path: '/people', component: People },
    { path: '/ai', component: AI, meta: { page: true } },
    { path: '/diagram', component: Diagram },
    { path: '/:rest(.*)*', component: NotFound },
  ],
  scrollBehavior,
})

// A new page opens at the top; the browser's back and forward return to
// where the page was left, once its rows have loaded tall enough to scroll
// there; a change within the page (a filter, a tab, a search) stays put.
function scrollBehavior(to, from, saved) {
  if (saved) {
    return new Promise((resolve) => {
      const start = Date.now()
      const wait = () => {
        if (document.documentElement.scrollHeight - window.innerHeight >= saved.top || Date.now() - start > 2000) resolve(saved)
        else setTimeout(wait, 50)
      }
      wait()
    })
  }
  if (to.path === from.path) return false
  return { top: 0 }
}

// Opening a table counts as a visit, for the sidebar's recent tables.
router.afterEach((to) => {
  const name = to.path.match(/^\/t\/([^/]+)/)?.[1]
  if (name && state.schema?.tables.some((t) => t.name === name)) visited(decodeURIComponent(name))
})

router.beforeEach(async (to) => {
  if (!state.session) await loadSession()
  if (needsLogin()) return to.path === '/login' ? true : { path: '/login', query: { next: to.fullPath } }
  if (to.path === '/login') return '/'
  // At the root, before a database is picked, there is only the picker.
  if (picking()) return to.path === '/' ? true : '/'
  if (!state.schema) await loadSchema()
  return true
})
