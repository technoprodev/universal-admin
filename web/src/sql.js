import { quote } from './structure.js'
// Splitting a script into statements, for "run the statement the cursor is
// in". A semicolon ends a statement only outside quotes ('...', "...",
// `...`), comments (-- and /* */) and Postgres dollar quotes ($$...$$,
// $fn$...$fn$), so a ; inside a string or a function body doesn't cut it.

// statements returns [{ text, start, end }] for each non-empty statement,
// with start and end as offsets into the script (end excludes the ;).
export function statements(script) {
  const out = []
  let start = 0
  let i = 0
  const n = script.length
  const push = (end) => {
    const raw = script.slice(start, end)
    const text = raw.trim()
    if (text && !onlyComments(text)) {
      const lead = raw.length - raw.trimStart().length
      out.push({ text, start: start + lead, end: start + lead + text.length })
    }
  }
  while (i < n) {
    const c = script[i]
    const next = script[i + 1]
    if (c === '-' && next === '-') {
      const nl = script.indexOf('\n', i)
      i = nl < 0 ? n : nl + 1
    } else if (c === '/' && next === '*') {
      const close = script.indexOf('*/', i + 2)
      i = close < 0 ? n : close + 2
    } else if (c === "'" || c === '"' || c === '`') {
      i = closeQuote(script, i, c)
    } else if (c === '$') {
      const tag = /^\$[A-Za-z_]*\$/.exec(script.slice(i))
      if (tag) {
        const close = script.indexOf(tag[0], i + tag[0].length)
        i = close < 0 ? n : close + tag[0].length
      } else {
        i++
      }
    } else if (c === ';') {
      push(i)
      start = i + 1
      i++
    } else {
      i++
    }
  }
  push(n)
  return out
}

// closeQuote finds the end of a quoted run; a doubled quote ('it''s') and a
// backslash escape stay inside it.
function closeQuote(s, i, q) {
  let j = i + 1
  while (j < s.length) {
    if (s[j] === '\\') {
      j += 2
    } else if (s[j] === q) {
      if (s[j + 1] === q) j += 2
      else return j + 1
    } else {
      j++
    }
  }
  return s.length
}

function onlyComments(text) {
  return text.replace(/--[^\n]*/g, '').replace(/\/\*[\s\S]*?\*\//g, '').trim() === ''
}

// statementAt picks what to run for a cursor or selection: the selected text
// when there is one, otherwise the statement the cursor is in or right after.
export function statementAt(script, selStart, selEnd = selStart) {
  if (selEnd > selStart) {
    const picked = script.slice(selStart, selEnd).trim()
    return picked ? { text: picked.replace(/;\s*$/, ''), start: selStart, end: selEnd } : null
  }
  const list = statements(script)
  // The one the cursor is in, or ends just before (after its ;), or the last one before the cursor.
  let best = null
  for (const st of list) {
    if (selStart >= st.start && selStart <= st.end + 1) return st
    if (st.end <= selStart) best = st
  }
  return best || list[0] || null
}

// The words after which a table's name comes, and how a table is named in
// a statement: FROM orders o, JOIN customers AS c, UPDATE outlets.
const tableWords = /\b(from|join|update|into|table)\s+$/i
const tableRefs = /\b(?:from|join|update|into)\s+[`"[]?(\w+)[`"\]]?(?:\s+(?:as\s+)?(?!(?:where|on|join|left|right|inner|outer|cross|full|set|values|group|order|limit|having|union|natural|using)\b)(\w+))?/gi

// suggest offers table and column names for the word being typed at cursor:
// after FROM or JOIN, the tables; after "o." (an alias or a table), that
// table's columns; anywhere else, the columns of the tables the statement
// names (of every table while it names none yet), then the tables. Nothing
// inside a string or a comment. Without a word typed, it offers names only
// when asked (force: Ctrl+Space) or after a dot. It returns the range the
// chosen name replaces and up to max names.
export function suggest(script, cursor, schema, max = 8, force = false) {
  const tables = schema?.tables || []
  const none = { from: cursor, to: cursor, items: [] }
  const st = statementAt(script, cursor)
  const start = st && cursor >= st.start ? st.start : 0
  const before = script.slice(start, cursor)
  // Inside a string or a comment: an odd number of quotes, or a -- on this line.
  if ((before.match(/'/g) || []).length % 2 === 1 || /--[^\n]*$/.test(before)) return none
  const m = before.match(/(?:([\w]+)\.)?(\w*)$/)
  const qualifier = m[1]
  const word = m[2]
  const from = cursor - word.length
  const end = cursor + (script.slice(cursor).match(/^\w*/)[0].length)
  const statement = script.slice(start, st && st.end > cursor ? st.end : script.length)
  const refs = new Map() // alias or name -> table
  for (const r of statement.matchAll(tableRefs)) {
    const t = tables.find((x) => x.name.toLowerCase() === r[1].toLowerCase())
    if (!t) continue
    refs.set(t.name.toLowerCase(), t)
    if (r[2]) refs.set(r[2].toLowerCase(), t)
  }
  const starts = (name) => name.toLowerCase().startsWith(word.toLowerCase()) && name.toLowerCase() !== word.toLowerCase()
  let items = []
  if (qualifier) {
    const t = refs.get(qualifier.toLowerCase()) || tables.find((x) => x.name.toLowerCase() === qualifier.toLowerCase())
    if (!t) return none
    items = t.columns.filter((c) => !word || starts(c.name)).map((c) => ({ name: c.name, kind: 'column', of: t.name }))
  } else {
    if (!word && !force) return none
    const tableItems = tables.filter((t) => starts(t.name)).map((t) => ({ name: t.name, kind: 'table' }))
    if (tableWords.test(before.slice(0, from))) {
      items = tableItems
    } else {
      // The statement's tables; while it names none, every table (only for
      // a typed word: all columns of all tables would be no help).
      const sources = refs.size ? [...new Set(refs.values())] : word ? tables : []
      const byName = new Map()
      for (const t of sources) {
        for (const c of t.columns) {
          if (!starts(c.name)) continue
          const seen = byName.get(c.name)
          if (seen) seen.in++
          else byName.set(c.name, { name: c.name, kind: 'column', of: t.name, in: 1 })
        }
      }
      const columnItems = [...byName.values()].map(({ in: n, ...item }) => (n > 1 ? { ...item, of: `${n} tables` } : item))
      items = [...columnItems, ...tableItems]
    }
  }
  return { from, to: end, items: items.slice(0, max) }
}

// schemaForAI writes the tables and columns an account can see as short
// text to paste into an AI, so it can write SQL for this database without
// being given any access. Hidden columns and secrets aren't in the schema,
// so they aren't here either. db is { driver, version, name } from setup.
const dialect = { sqlite: 'SQLite', mysql: 'MySQL', postgres: 'PostgreSQL', sqlserver: 'SQL Server' }
export function schemaForAI(schema, db = {}) {
  const lines = []
  const engine = [dialect[db.driver] || db.driver, db.version].filter(Boolean).join(' ')
  if (engine) lines.push(`Database: ${engine}${db.name ? ` (${db.name})` : ''}. Write SQL for it.`)
  lines.push('Tables and columns I can see (hidden columns are left out):', '')
  for (const t of schema?.tables || []) {
    lines.push(t.name + (t.comment ? ` -- ${t.comment}` : ''))
    for (const c of t.columns) {
      const parts = c.relation ? [] : [c.type] // a link says what it links to instead
      if (c.name === t.primary_key) parts.push('key')
      if (c.relation) parts.push(`links to ${c.relation.table}.${c.relation.key || 'id'}`)
      if (c.options?.length) parts.push('one of: ' + c.options.map((o) => (typeof o === 'object' ? o.value : o)).join(', '))
      if (c.required) parts.push('required')
      if (c.unique && c.name !== t.primary_key) parts.push('unique')
      if (c.comment) parts.push(`-- ${c.comment}`)
      lines.push(`  ${c.name} ${parts.join(', ')}`)
    }
    for (const set of t.unique_together || []) lines.push(`  unique together: ${set.join(', ')}`)
    lines.push('')
  }
  return lines.join('\n').trimEnd() + '\n'
}

// writeFor writes a ready statement for a table, in the database's own
// SQL, to read through and finish before running: kind is select, insert,
// update or delete. Columns the database fills itself (the key that counts
// up, read-only ones) are left out of INSERT and UPDATE, and each value has
// its column's name beside it.
export function writeFor(kind, table, driver) {
  const q = (n) => quote(driver, n)
  const t = q(table.name)
  const key = table.primary_key
  const cols = table.columns
  const editable = cols.filter((c) => !c.readonly && c.name !== key)
  const sample = (c) => {
    if (c.nullable) return 'NULL'
    switch (c.type) {
      case 'int':
      case 'decimal':
      case 'relation':
        return '0'
      case 'bool':
        return driver === 'postgres' ? 'FALSE' : '0'
      case 'date':
        return 'CURRENT_DATE'
      case 'datetime':
        return 'CURRENT_TIMESTAMP'
      case 'json':
        return "'{}'"
    }
    return "''"
  }
  const where = key ? `WHERE ${q(key)} = 0` : 'WHERE 1 = 0'
  switch (kind) {
    case 'select': {
      const list = cols.map((c) => q(c.name)).join(', ')
      const order = key ? `\nORDER BY ${q(key)} DESC` : ''
      if (driver === 'sqlserver') return `SELECT TOP 100 ${list}\nFROM ${t}${order};`
      return `SELECT ${list}\nFROM ${t}${order}\nLIMIT 100;`
    }
    case 'insert': {
      const values = editable.map((c, i) => `  ${sample(c)}${i < editable.length - 1 ? ',' : ''} -- ${c.name}`)
      return `INSERT INTO ${t} (${editable.map((c) => q(c.name)).join(', ')})\nVALUES (\n${values.join('\n')}\n);`
    }
    case 'update': {
      const sets = editable.map((c, i) => `  ${q(c.name)} = ${sample(c)}${i < editable.length - 1 ? ',' : ''}`)
      return `UPDATE ${t} SET\n${sets.join('\n')}\n${where};`
    }
    case 'delete':
      return `DELETE FROM ${t}\n${where};`
  }
  return ''
}
