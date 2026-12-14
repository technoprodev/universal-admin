// The JSON API (routes are listed in internal/api/api.go). Paths are
// relative, so the app works at any sub-path behind a proxy.

// What a status means when the answer isn't Universal Admin's own (no JSON
// error): a proxy or tunnel in front (nginx, Cloudflare) saying the program
// behind it didn't answer, which is the usual case for 502 to 504 and
// Cloudflare's 52x and 530.
function noAnswer(status) {
  if ((status >= 502 && status <= 504) || (status >= 520 && status <= 530)) {
    return `Universal Admin didn't answer (${status} from the address in front of it): it may have stopped, or the connection dropped.`
  }
  return `The server answered ${status}`
}

export class ApiError extends Error {
  constructor(status, body) {
    super(body?.error || noAnswer(status))
    this.status = status
    this.fields = body?.fields || {}
    this.needsConfirm = !!body?.needs_confirm
  }
}

let onUnauthorized = () => {}
export function whenLoggedOut(fn) {
  onUnauthorized = fn
}

async function call(method, path, body, signal) {
  let res
  try {
    res = await fetch('api/' + path, {
      method,
      signal,
      credentials: 'same-origin',
      // The server refuses writes that aren't JSON, which stops forged requests.
      headers: method === 'GET' ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch (e) {
    if (e?.name === 'AbortError') throw e
    throw new ApiError(0, { error: "Can't reach the server. Is it still running?" })
  }
  let data = null
  try {
    data = await res.json()
  } catch {
    // An empty or non-JSON body: the status says enough.
  }
  if (!res.ok) {
    if (res.status === 401 && path !== 'login') onUnauthorized()
    throw new ApiError(res.status, data)
  }
  return data
}

const e = encodeURIComponent

export const api = {
  session: () => call('GET', 'session'),
  login: (body) => call('POST', 'login', body),
  databases: () => call('GET', 'databases'),
  routines: () => call('GET', 'routines'),
  load: (sql) => call('POST', 'load', { sql }),
  people: () => call('GET', 'people'),
  createAccount: (body) => call('POST', 'people', body),
  changeAccount: (name, body) => call('PATCH', `people/${e(name)}`, body),
  dropAccount: (name) => call('DELETE', `people/${e(name)}`),
  logout: () => call('POST', 'logout'),
  schema: () => call('GET', 'schema'),
  setup: () => call('GET', 'setup'),
  stats: () => call('GET', 'stats'),
  list: (table, params) => call('POST', `tables/${e(table)}/list`, params),
  get: (table, id) => call('GET', `tables/${e(table)}/rows/${e(id)}`),
  create: (table, data) => call('POST', `tables/${e(table)}/rows`, data),
  update: (table, id, data) => call('PATCH', `tables/${e(table)}/rows/${e(id)}`, data),
  remove: (table, id) => call('DELETE', `tables/${e(table)}/rows/${e(id)}`),
  setFile: (table, id, column, data) => call('POST', `tables/${e(table)}/rows/${e(id)}/files/${e(column)}`, { data }),
  importRows: (table, rows, check) => call('POST', `tables/${e(table)}/import`, { rows, check }),
  emptyTable: (table, confirm) => call('POST', `tables/${e(table)}/empty`, { confirm }),
  bulkSet: (table, ids, set) => call('POST', `tables/${e(table)}/bulk`, { ids, set }),
  bulkDelete: (table, ids) => call('POST', `tables/${e(table)}/bulk`, { ids, delete: true }),
  options: (table, column, { q = '', ids, limit } = {}) => {
    const p = new URLSearchParams()
    if (q) p.set('q', q)
    if (ids) p.set('ids', ids.join(','))
    if (limit) p.set('limit', limit)
    return call('GET', `tables/${e(table)}/columns/${e(column)}/options?${p}`)
  },
  viewList: (view, params) => call('POST', `views/${e(view)}/list`, params),
  counts: (table, params) => call('POST', `tables/${e(table)}/counts`, params),
  relatedCounts: (table, id) => call('GET', `tables/${e(table)}/rows/${e(id)}/related`),
  search: (q) => call('POST', 'search', { q }),
  processes: () => call('GET', 'processes'),
  stopProcess: (id) => call('POST', `processes/${e(id)}/stop`),
  query: (sql, allowChanges = false, explain = false, signal = undefined) => call('POST', 'query', { sql, ...(allowChanges && { allow_changes: true }), ...(explain && { explain: true }) }, signal),
  // queryFile fetches every row of a reading query as a CSV or Excel file (a Blob).
  queryFile: (sql, format) => file(`query/${format}`, { sql }), // format: csv or xlsx
  // listFile fetches a table's list as filtered, every row, as a CSV or Excel file.
  listFile: (table, params, format) => file(`tables/${e(table)}/${format}`, params), // format: csv or xlsx
  // sqlFile fetches a table, or with none the whole database, as SQL that makes it again with every row.
  sqlFile: (table) => file(table ? `tables/${e(table)}/sql` : 'sql', {}),
  // backupFile fetches a full backup made by the database's own tool, or a SQLite file's copy.
  backupFile: () => file('backup', {}),
}

// file posts a request whose answer is a file (a Blob); errors still come as JSON.
async function file(path, body) {
  const res = await fetch('api/' + path, { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
  if (!res.ok) throw new ApiError(res.status, await res.json().catch(() => null))
  return res.blob()
}

// save hands a Blob to the browser as a download named name.
export function save(blob, name) {
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = name
  a.click()
  URL.revokeObjectURL(a.href)
}
