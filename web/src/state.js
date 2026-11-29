import { reactive } from 'vue'
import { api } from './api.js'

// App-wide state: who is logged in, and the model the server resolved.
export const state = reactive({
  session: null, // { login_required, user, app_name }
  schema: null, // { app_name, tables: [...], views: [...] }
  toast: { text: '', kind: 'info', seq: 0 },
})

export async function loadSession() {
  state.session = await api.session()
  document.title = state.session.app_name
  return state.session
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

// toast shows a short message in the corner; App.vue displays it.
export function toast(text, kind = 'info') {
  state.toast = { text, kind, seq: state.toast.seq + 1 }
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
