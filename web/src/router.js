import { createRouter, createWebHistory } from 'vue-router'
import { state, loadSession, loadSchema, needsLogin } from './state.js'
import Login from './pages/Login.vue'
import Home from './pages/Home.vue'
import TableList from './pages/TableList.vue'
import Record from './pages/Record.vue'
import ViewList from './pages/ViewList.vue'
import Setup from './pages/Setup.vue'

// Clean paths (/t/customers): the server answers any page path with the app.
// The base comes from <base href>, which the server sets from base_path, so
// the app also works behind a proxy at a sub-path.
const base = new URL(document.baseURI).pathname

// Links from before clean paths (/#/t/customers) still land on their page.
if (location.hash.startsWith('#/')) {
  history.replaceState(null, '', base + location.hash.slice(2))
}

export const router = createRouter({
  history: createWebHistory(base),
  routes: [
    { path: '/', component: Home },
    { path: '/login', component: Login, meta: { bare: true } },
    { path: '/t/:table', component: TableList },
    { path: '/t/:table/new', component: Record, props: (r) => ({ table: r.params.table, id: null }) },
    { path: '/t/:table/r/:id', component: Record, props: (r) => ({ table: r.params.table, id: r.params.id }) },
    { path: '/v/:view', component: ViewList },
    { path: '/setup', component: Setup },
    { path: '/:rest(.*)*', redirect: '/' },
  ],
})

router.beforeEach(async (to) => {
  if (!state.session) await loadSession()
  if (needsLogin()) return to.path === '/login' ? true : { path: '/login', query: { next: to.fullPath } }
  if (to.path === '/login') return '/'
  if (!state.schema) await loadSchema()
  return true
})
