import { createRouter, createWebHashHistory } from 'vue-router'
import TableView from './components/TableView.vue'
import RecordForm from './components/RecordForm.vue'

export default createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/', redirect: '/table' },
    {
      path: '/table',
      component: { template: '<p class="empty-state">Select a table from the sidebar.</p>' },
    },
    { path: '/table/:name',           component: TableView },
    { path: '/table/:name/new',       component: RecordForm },
    { path: '/table/:name/:id/edit',  component: RecordForm },
  ],
})
