// Rights in words, for the People page: "Can view Customers and Outlets",
// "Can edit only Email in Customers". labelOf(table) gives a table's name
// on screen, labelOfColumn(table, column) a column's.

const VERBS = [
  ['view', 'view'],
  ['add', 'add to'],
  ['edit', 'edit'],
  ['delete', 'delete from'],
]

// list joins names the way people write them: "A", "A and B", "A, B and C".
export function list(names) {
  if (names.length <= 1) return names.join('')
  return names.slice(0, -1).join(', ') + ' and ' + names.at(-1)
}

// rightsLines says what an account may do in this database, one line per
// set of tables, plus a line for each table it reaches only column by
// column. Rights on the same tables share a line ("Can view and edit
// Customers"); rights on all of allTables say "every table".
export function rightsLines(account, labelOf = (t) => t, labelOfColumn = (t, c) => c, allTables = []) {
  if (account.superuser) return ['Can do everything, in every database, and manage accounts.']
  const lines = []
  const byTables = new Map() // "every" or the tables' names joined -> [verbs, tables]
  for (const [key, words] of VERBS) {
    const names = Object.entries(account.tables)
      .filter(([, r]) => r[key])
      .map(([t]) => t)
      .sort()
    const every = account.every[key] || (allTables.length > 0 && allTables.every((t) => names.includes(t)))
    if (!every && !names.length) continue
    const id = every ? 'every' : names.join(',')
    if (!byTables.has(id)) byTables.set(id, [[], every ? null : names])
    byTables.get(id)[0].push(words)
  }
  for (const [verbs, names] of byTables.values()) {
    const what = names ? list(names.map(labelOf).sort((a, b) => a.localeCompare(b))) : 'every table'
    // "view, add to and edit" reads oddly: the last verb keeps its preposition only.
    const plain = verbs.map((v, i) => (i < verbs.length - 1 ? v.split(' ')[0] : v))
    lines.push(`Can ${list(plain)} ${what}`)
  }
  for (const [table, cols] of Object.entries(account.columns || {}).sort(([a], [b]) => a.localeCompare(b))) {
    for (const [key, words] of VERBS) {
      if (account.every[key] || account.tables[table]?.[key]) continue // the whole table already
      const names = Object.entries(cols)
        .filter(([, r]) => r[key])
        .map(([c]) => labelOfColumn(table, c))
      if (names.length) lines.push(`Can ${words} only ${list(names)} in ${labelOf(table)}`)
    }
  }
  if (account.manages) lines.push('Can create accounts and give rights')
  if (!lines.length) lines.push('No rights in this database')
  return lines
}

const none = () => ({ view: false, add: false, edit: false, delete: false })

// editable says whether the page may change an account: people who log in,
// with plain names, not superusers, not yourself.
export function editable(account, me) {
  return account.can_login && !account.superuser && account.name !== me && /^[a-z_][a-z0-9_]{0,62}$/.test(account.name)
}

// draftOf is an account's rights as the editor holds them: every table and
// column named, so checkboxes have something to bind to.
export function draftOf(account, tables) {
  const out = { every: { ...none(), ...(account?.every || {}) }, tables: {}, columns: {} }
  for (const t of tables) {
    out.tables[t.name] = { ...none(), ...(account?.tables[t.name] || {}) }
    out.columns[t.name] = {}
    for (const c of t.columns) out.columns[t.name][c.name] = { ...none(), ...(account?.columns[t.name]?.[c.name] || {}) }
  }
  return out
}

// changesOf compares the editor with the account: only what differs is sent,
// so rights the page didn't touch stay as they are.
export function changesOf(before, after) {
  const out = { tables: {}, columns: {} }
  if (JSON.stringify(after.every) !== JSON.stringify(before.every)) out.every = after.every
  for (const [t, r] of Object.entries(after.tables)) {
    if (JSON.stringify(r) !== JSON.stringify(before.tables[t])) out.tables[t] = r
  }
  for (const [t, cols] of Object.entries(after.columns)) {
    for (const [c, r] of Object.entries(cols)) {
      if (JSON.stringify(r) !== JSON.stringify(before.columns[t][c])) (out.columns[t] ||= {})[c] = r
    }
  }
  return out
}

// changeWords says a change in words, for the confirmation:
// ["Give: view Orders, edit Orders", "Take away: delete Customers"].
export function changeWords(before, changes, labelOf = (t) => t, labelOfColumn = (t, c) => c) {
  const give = []
  const take = []
  for (const [key, words] of VERBS) {
    if (changes.every?.[key] && !before.every[key]) give.push(`${words} every table, those made later too`)
    if (changes.every && !changes.every[key] && before.every[key]) take.push(`${words} every table`)
  }
  for (const [t, r] of Object.entries(changes.tables)) {
    for (const [key, words] of VERBS) {
      if (r[key] && !before.tables[t][key]) give.push(`${words} ${labelOf(t)}`)
      if (!r[key] && before.tables[t][key]) take.push(`${words} ${labelOf(t)}`)
    }
  }
  for (const [t, cols] of Object.entries(changes.columns)) {
    for (const [c, r] of Object.entries(cols)) {
      for (const [key, words] of VERBS.slice(0, 3)) {
        const what = `${words} ${labelOfColumn(t, c)} in ${labelOf(t)}`
        if (r[key] && !before.columns[t][c][key]) give.push(what)
        if (!r[key] && before.columns[t][c][key]) take.push(what)
      }
    }
  }
  const out = []
  if (give.length) out.push('Give: ' + give.join(', '))
  if (take.length) out.push('Take away: ' + take.join(', '))
  return out
}

// newPassword makes a password that is easy to read out and hard to guess.
export function newPassword() {
  const chars = 'abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789'
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  return Array.from(bytes, (b) => chars[b % chars.length]).join('')
}
