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

// A phone's browser paints its own bar above the page in the colour the
// page names; without one it picks a grey that doesn't match the header.
// The header is the raised surface, so the bar takes that colour, read
// from the theme in use once its stylesheet has applied.
const meta = document.createElement('meta')
meta.name = 'theme-color'
document.head.appendChild(meta)
function syncBar() {
  requestAnimationFrame(() => {
    const c = getComputedStyle(document.documentElement).getPropertyValue('--color-bg-raised').trim()
    // Pure white seems to be taken as "no colour" by Chrome on Android,
    // which then tints the bar itself; a white one step off is used as is.
    if (c) meta.content = /^(#fff|#ffffff|white)$/i.test(c) ? '#fefefe' : c
  })
}
link.addEventListener('load', syncBar)
midnight.addEventListener('load', syncBar)
matchMedia('(prefers-color-scheme: dark)').addEventListener('change', syncBar)

function apply(t) {
  link.media = t === 'dark' ? 'all' : t === 'system' ? '(prefers-color-scheme: dark)' : 'not all'
  midnight.media = t === 'midnight' ? 'all' : 'not all'
  // Native parts (scrollbars, date pickers) follow the choice too.
  document.documentElement.style.colorScheme = t === 'system' ? '' : t === 'light' ? 'light' : 'dark'
  syncBar()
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
