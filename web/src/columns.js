import { reactive } from 'vue'

// Which columns each list shows, when someone picked them in the list's
// Columns menu: kept in this browser for this admin and database, like the
// pins. A table nobody picked for shows the team's set (list_columns in the
// config, or the admin's own pick of up to 8).
const KEY = 'ua-columns:' + location.host + new URL(document.baseURI).pathname

function load() {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) || '{}')
    return v && typeof v === 'object' && !Array.isArray(v) ? v : {}
  } catch {
    return {}
  }
}

export const chosen = reactive(load())

// setColumns keeps names as the table's list, or forgets the pick (null).
export function setColumns(table, names) {
  if (names) chosen[table] = names
  else delete chosen[table]
  try {
    localStorage.setItem(KEY, JSON.stringify(chosen))
  } catch {
    // storage refused: the pick lasts for this visit
  }
}
