import { createApp } from 'vue'
// Alloy's fonts first, then the kit; served from the binary itself (no outside
// requests), and only the alphabets a page uses are fetched.
import '@alloyhtml/css/dist/fonts/fonts.css'
import '@alloyhtml/css/dist/alloy.min.css'
import './app.css'
import './theme.js'
import App from './App.vue'
import { router } from './router.js'
import { whenLoggedOut } from './api.js'
import { state } from './state.js'
import { stopTapThrough } from './tapthrough.js'

// A 401 anywhere means the login ran out: back to the login page.
whenLoggedOut(() => {
  if (state.session) state.session.user = null
  const next = router.currentRoute.value.fullPath
  if (router.currentRoute.value.path !== '/login') router.push({ path: '/login', query: { next } })
})

// A tap on a menu sheet's backdrop only closes it (see tapthrough.js).
stopTapThrough()

createApp(App).use(router).mount('#app')
