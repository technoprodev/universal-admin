import { ref, watch } from 'vue'
import darkTheme from '@alloyhtml/css/dist/themes/dark.min.css?url'

// Light, dark, or following the device. Alloy's dark theme is a stylesheet,
// switched on by its media attribute; the choice is kept per browser.
const KEY = 'ua-theme'
const read = () => {
  try {
    return localStorage.getItem(KEY) || 'system'
  } catch {
    return 'system'
  }
}

export const theme = ref(read())

const link = document.createElement('link')
link.rel = 'stylesheet'
link.href = darkTheme
document.head.appendChild(link)

function apply(t) {
  link.media = t === 'dark' ? 'all' : t === 'light' ? 'not all' : '(prefers-color-scheme: dark)'
  // Native parts (scrollbars, date pickers) follow the choice too.
  document.documentElement.style.colorScheme = t === 'system' ? '' : t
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

const order = ['system', 'light', 'dark']
export function nextTheme() {
  theme.value = order[(order.indexOf(theme.value) + 1) % order.length]
}
export const themeLabel = { system: 'Theme: follows your device', light: 'Theme: light', dark: 'Theme: dark' }
