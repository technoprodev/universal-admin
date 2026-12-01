import { reactive, watch } from 'vue'

// How the app looks, chosen by each person in the Appearance panel and kept
// in this browser (the theme lives in theme.js). Each choice is set on
// <html> as a data attribute; app.css does the rest.
const KEY = 'ua-appearance'

export const defaults = {
  text: 'normal', // normal (14px) or large (16px)
  density: 'compact', // compact or comfortable rows in lists
  width: 'centred', // reading pages: centred column or full width
  sidebar: 'plain', // plain or navy
  stripes: false, // striped rows in lists
  border: true, // cards have a border
  shadow: false, // cards have a shadow
  rounded: true, // rounded corners on cards, buttons and fields
  cardFill: true, // cards have their own background
  pageFill: false, // the page behind the cards takes the cards' background
}

function load() {
  try {
    const saved = JSON.parse(localStorage.getItem(KEY) || '{}')
    return Object.fromEntries(Object.entries(defaults).map(([k, v]) => [k, typeof saved[k] === typeof v ? saved[k] : v]))
  } catch {
    return { ...defaults }
  }
}

export const appearance = reactive(load())

function apply() {
  const d = document.documentElement.dataset
  for (const [k, v] of Object.entries(appearance)) d[k] = typeof v === 'boolean' ? (v ? 'on' : 'off') : v
  try {
    localStorage.setItem(KEY, JSON.stringify(appearance))
  } catch {
    // Private windows may refuse storage: the choice lasts for this visit.
  }
}
apply()
watch(appearance, apply)

export function resetAppearance() {
  Object.assign(appearance, defaults)
}
