import { createApp } from 'vue'
import '@alloyhtml/css/dist/alloy.min.css'
import './app.css'
import './theme.js'
import App from './App.vue'
import { router } from './router.js'
import { whenLoggedOut } from './api.js'
import { state } from './state.js'

// A 401 anywhere means the login ran out: back to the login page.
whenLoggedOut(() => {
  if (state.session) state.session.user = null
  const next = router.currentRoute.value.fullPath
  if (router.currentRoute.value.path !== '/login') router.push({ path: '/login', query: { next } })
})

createApp(App).use(router).mount('#app')
