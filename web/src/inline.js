import { api } from './api.js'
import { rememberLabel } from './state.js'
import { systemColumn } from './meaning.js'

// Changing one cell of a list in place (DataTable, double-click), for the
// table lists and the tabs of linked rows under a record alike.

// inlineEditable says whether column c of table t can be changed in a cell:
// any column the form would let you change, except long text, JSON and
// files, which need the form's room.
export function inlineEditable(t, c) {
  return (
    !!t.permissions.update &&
    !!t.primary_key &&
    c.key !== t.primary_key &&
    !c.readonly &&
    !systemColumn(t, c) &&
    !['textarea', 'json', 'none'].includes(c.widget) &&
    c.type !== 'binary'
  )
}

// whyNotInline says in words why column c of table t can't be changed in a
// cell, for a double-click on it; '' when it can, or when nothing in the list
// can be (then a click just opens the row).
export function whyNotInline(t, c) {
  if (!t.permissions.update || !t.primary_key) return ''
  if (c.key === t.primary_key) return `${c.label} is the row's key, so it can't be changed here.`
  if (systemColumn(t, c)) return `${c.label} is filled in automatically, so it can't be changed.`
  if (c.readonly) return `${c.label} can't be changed.`
  if (['textarea', 'json'].includes(c.widget)) return `${c.label} is changed in the row's form: click the row to open it.`
  if (inlineEditable(t, c)) return ''
  return `${c.label} can't be changed here: click the row to open it.`
}

// saveCell saves one cell of row and puts the row as saved back into rows.
// It throws the server's refusal, which DataTable shows in the cell.
export async function saveCell(t, rows, row, key, value) {
  const res = await api.update(t.name, row.id, { [key]: value })
  for (const [col, label] of Object.entries(res.labels || {})) rememberLabel(t.name, col, res.values[col], label)
  const i = rows.findIndex((r) => r.id === row.id)
  if (i >= 0) rows[i] = { ...row, values: { ...row.values, ...res.values }, labels: { ...row.labels, ...res.labels } }
}
