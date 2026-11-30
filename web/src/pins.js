import { reactive } from 'vue'

// Pinned and recently opened tables, kept in this browser for this admin
// and database: a convenience, so nothing on the server, and a private
// window or another device simply starts empty.
const KEY = 'ua-tables:' + location.host + new URL(document.baseURI).pathname
const RECENT = 5

function load() {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) || '{}')
    return { pinned: Array.isArray(v.pinned) ? v.pinned : [], recent: Array.isArray(v.recent) ? v.recent : [] }
  } catch {
    return { pinned: [], recent: [] }
  }
}

export const pins = reactive(load())

function save() {
  try {
    localStorage.setItem(KEY, JSON.stringify(pins))
  } catch {
    // storage refused: pins last for this visit
  }
}

export const isPinned = (name) => pins.pinned.includes(name)

export function togglePin(name) {
  pins.pinned = isPinned(name) ? pins.pinned.filter((n) => n !== name) : [...pins.pinned, name]
  save()
}

export function visited(name) {
  pins.recent = [name, ...pins.recent.filter((n) => n !== name)].slice(0, RECENT)
  save()
}
