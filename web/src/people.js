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
// kind of right, plus a line for each table it reaches only column by column.
export function rightsLines(account, labelOf = (t) => t, labelOfColumn = (t, c) => c) {
  if (account.superuser) return ['Can do everything, in every database, and manage accounts.']
  const lines = []
  for (const [key, words] of VERBS) {
    if (account.every[key]) {
      lines.push(`Can ${words} every table`)
      continue
    }
    const tables = Object.entries(account.tables)
      .filter(([, r]) => r[key])
      .map(([t]) => labelOf(t))
      .sort((a, b) => a.localeCompare(b))
    if (tables.length) lines.push(`Can ${words} ${list(tables)}`)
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
