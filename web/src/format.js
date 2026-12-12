// How values read on screen. The API sends one shape per type on every
// database: numbers, decimal strings, "2024-12-31" dates, booleans.

// driverName is each database kind by the name its makers give it.
export const driverName = { sqlite: 'SQLite', mysql: 'MySQL', postgres: 'PostgreSQL', sqlserver: 'SQL Server' }

export function optionLabel(col, value) {
  const o = col.options?.find((o) => String(o.value) === String(value))
  return o ? o.label : String(value)
}

export function shortText(value, max = 120) {
  const s = String(value)
  return s.length > max ? s.slice(0, max - 1) + '…' : s
}

export function isEmpty(v) {
  return v === null || v === undefined || v === ''
}

// sortParam and friends keep a list's state in the URL (?s=-created_at&p=2),
// so a filtered list can be bookmarked or shared.
export function readSort(s) {
  if (!s) return null
  return s.startsWith('-') ? { column: s.slice(1), desc: true } : { column: s, desc: false }
}

export function writeSort(sort) {
  if (!sort) return undefined
  return (sort.desc ? '-' : '') + sort.column
}

export function readFilters(f) {
  if (!f) return {}
  try {
    const v = JSON.parse(f)
    return v && typeof v === 'object' && !Array.isArray(v) ? v : {}
  } catch {
    return {}
  }
}

// activeFilters drops empty filter values, so they don't reach the URL.
export function activeFilters(filters) {
  const out = {}
  for (const [k, v] of Object.entries(filters)) {
    if (v === undefined || v === '') continue
    if (Array.isArray(v) && !v.length) continue
    if (v && typeof v === 'object' && !Array.isArray(v) && isEmpty(v.min) && isEmpty(v.max)) continue
    out[k] = v
  }
  return out
}

// singular: one of a table's label, for "1 project". A part in brackets, as
// in "Projects (Owner)", is left as it is: "Project (Owner)".
export function singular(label) {
  const m = label.match(/^(.*?)(\s*\(.*\))?$/)
  const word = m[1]
  const one = word.endsWith('ies') ? word.slice(0, -3) + 'y' : word.endsWith('s') && !word.endsWith('ss') ? word.slice(0, -1) : word
  return one + (m[2] || '')
}

// rowsWords: how many rows a table has, "1,234 rows", or "about 1.2M rows"
// when the database only estimates.
export function rowsWords(s) {
  if (!s) return ''
  const n = s.estimated ? new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 1 }).format(s.rows) : s.rows.toLocaleString()
  return `${s.estimated ? 'about ' : ''}${n} ${s.rows === 1 && !s.estimated ? 'row' : 'rows'}`
}

// bytesWords: a size on disk, "340 MB"; "" when unknown.
export function bytesWords(n) {
  if (!n) return ''
  const units = ['bytes', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024
    i++
  }
  return `${i ? n.toFixed(n < 10 ? 1 : 0) : n} ${units[i]}`
}

// parseCSV reads CSV text (RFC 4180: quotes, doubled quotes, line breaks in
// quotes, CRLF or LF, a leading BOM) into rows of strings, skipping blank lines.
export function parseCSV(text) {
  const rows = []
  let row = []
  let cell = ''
  let quoted = false
  text = text.replace(/^\uFEFF/, '')
  for (let i = 0; i < text.length; i++) {
    const ch = text[i]
    if (quoted) {
      if (ch === '"' && text[i + 1] === '"') {
        cell += '"'
        i++
      } else if (ch === '"') {
        quoted = false
      } else {
        cell += ch
      }
    } else if (ch === '"') {
      quoted = true
    } else if (ch === ',') {
      row.push(cell)
      cell = ''
    } else if (ch === '\n' || ch === '\r') {
      if (ch === '\r' && text[i + 1] === '\n') i++
      row.push(cell)
      if (row.length > 1 || row[0] !== '') rows.push(row)
      row = []
      cell = ''
    } else {
      cell += ch
    }
  }
  row.push(cell)
  if (row.length > 1 || row[0] !== '') rows.push(row)
  return rows
}

// polyTable finds the table a polymorphic *_type value points into. Rails
// and Laravel store a class name ("Review", "Admin::User",
// "App\\Models\\Post"): its snake_case plural is the table, matched against
// the tables there really are.
const irregular = { person: 'people', child: 'children', man: 'men', woman: 'women', mouse: 'mice', foot: 'feet', tooth: 'teeth' }
function plural(s) {
  const last = s.split('_').at(-1)
  if (irregular[last]) return s.slice(0, -last.length) + irregular[last]
  if (/[^aeiou]y$/.test(s)) return s.slice(0, -1) + 'ies'
  if (/(s|x|z|ch|sh)$/.test(s)) return s + 'es'
  return s + 's'
}
const snake = (s) => s.replace(/([A-Z]+)([A-Z][a-z])/g, '$1_$2').replace(/([a-z0-9])([A-Z])/g, '$1_$2').toLowerCase()
export function polyTable(type, tables) {
  if (type === null || type === undefined || type === '') return null
  const parts = String(type).split(/::|\\/).filter(Boolean)
  if (!parts.length) return null
  const base = snake(parts.at(-1))
  const full = parts.map(snake).join('_')
  for (const name of [plural(full), plural(base), full, base]) {
    const t = tables.find((x) => x.name === name)
    if (t) return t
  }
  return null
}
