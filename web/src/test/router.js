import { createRouter, createMemoryHistory, createWebHashHistory } from 'vue-router'

// A router that accepts any path, for mounting components that link.
// Hash history makes links render as the app's real hrefs (#/t/...).
export function testRouter({ hash = true } = {}) {
  return createRouter({
    history: hash ? createWebHashHistory() : createMemoryHistory(),
    routes: [{ path: '/:any(.*)*', component: { template: '<div />' } }],
  })
}
