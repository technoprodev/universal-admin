import { createRouter, createMemoryHistory, createWebHistory } from 'vue-router'

// A router that accepts any path, for mounting components that link.
// Web history makes links render as the app's real hrefs (/t/...).
export function testRouter({ web = true } = {}) {
  return createRouter({
    history: web ? createWebHistory() : createMemoryHistory(),
    routes: [{ path: '/:any(.*)*', component: { template: '<div />' } }],
  })
}
