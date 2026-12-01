import { ref, watch } from 'vue'
import darkTheme from '@alloyhtml/css/dist/themes/dark.min.css?url'
import midnightTheme from '@alloyhtml/css/dist/themes/midnight.min.css?url'

// Light, dark (graphite), midnight (navy), or following the device. Alloy's
// dark themes are stylesheets, switched on by their media attribute; the
// choice is kept per browser.
const KEY = 'ua-theme'
const read = () => {
  try {
    return localStorage.getItem(KEY) || 'system'
  } catch {
    return 'system'
  }
}

export const theme = ref(read())

function sheet(href) {
  const l = document.createElement('link')
  l.rel = 'stylesheet'
  l.href = href
  document.head.appendChild(l)
  return l
}
const link = sheet(darkTheme)
const midnight = sheet(midnightTheme)

function apply(t) {
  link.media = t === 'dark' ? 'all' : t === 'system' ? '(prefers-color-scheme: dark)' : 'not all'
  midnight.media = t === 'midnight' ? 'all' : 'not all'
  // Native parts (scrollbars, date pickers) follow the choice too.
  document.documentElement.style.colorScheme = t === 'system' ? '' : t === 'light' ? 'light' : 'dark'
}
apply(theme.value)

watch(theme, (t) => {
  apply(t)
  try {
    localStorage.setItem(KEY, t)
  } catch {
    // Private windows may refuse storage: the choice lasts for this visit.
  }
})
