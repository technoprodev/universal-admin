import { createRouter, createWebHashHistory } from 'vue-router'
import { state, loadSession, loadSchema, needsLogin } from './state.js'
import Login from './pages/Login.vue'
import Home from './pages/Home.vue'
import TableList from './pages/TableList.vue'
import Record from './pages/Record.vue'
import ViewList from './pages/ViewList.vue'
import Setup from './pages/Setup.vue'

// Hash routes (#/t/customers), so the server never needs to know them and
// the app works at any sub-path.
export const router = createRouter({
  history: createWebHashHistory(),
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
