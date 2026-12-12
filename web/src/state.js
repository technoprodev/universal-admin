import { reactive } from 'vue'
import { api } from './api.js'

// App-wide state: who is logged in, and the model the server resolved.
export const state = reactive({
  // { login_required, asks, user, app_name, query, picks, database, root }
  session: null,
  schema: null, // { tables: [...], views: [...] }
  toast: { text: '', kind: 'info', action: null, seq: 0 },
})

export async function loadSession() {
  state.session = await api.session()
  document.title = state.session.database && state.session.picks ? `${state.session.database.label} · ${state.session.app_name}` : state.session.app_name
  return state.session
}

// picking says the app is at its root, where people pick a database.
export function picking() {
  return state.session?.picks && !state.session.database
}

// databaseHref is the address of a database's pages when people pick one.
export function databaseHref(name) {
  return (state.session?.root || '/') + encodeURIComponent(name) + '/'
}

export async function loadSchema() {
  state.schema = await api.schema()
  return state.schema
}

export function needsLogin() {
  return state.session?.login_required && !state.session.user
}

export function table(name) {
  return state.schema?.tables.find((t) => t.name === name)
}

export function view(name) {
  return state.schema?.views.find((v) => v.name === name)
}

export function column(t, name) {
  return t?.columns.find((c) => c.name === name)
}

// Records' titles by their path, as each was last shown, so a child opened
// from a parent's tab can say "Back to Brand book 2026".
export const recordTitles = reactive({})

// toast shows a short message; App.vue displays it. kind: 'done' (something
// happened: a check in the brand blue), 'info' (a note) or 'error' (red, stays longer).
// action, { label, run }, adds one button, such as Undo.
export function toast(text, kind = 'info', action = null) {
  state.toast = { text, kind, action, seq: state.toast.seq + 1 }
}

// Labels of relation values seen anywhere, so a filter chip or a form can
// name a row without asking the server again: labels["customers.outlet_id"][1] = "Downtown".
const labels = reactive({})

export function rememberLabel(tableName, columnName, value, label) {
  const key = tableName + '.' + columnName
  if (!labels[key]) labels[key] = {}
  labels[key][String(value)] = label
}

export function knownLabel(tableName, columnName, value) {
  return labels[tableName + '.' + columnName]?.[String(value)]
}

// fetchLabels asks the server for labels not seen yet.
export async function fetchLabels(tableName, columnName, values) {
  const missing = values.filter((v) => v !== null && knownLabel(tableName, columnName, v) === undefined)
  if (!missing.length) return
  const res = await api.options(tableName, columnName, { ids: missing })
  for (const o of res.options) rememberLabel(tableName, columnName, o.value, o.label)
}
