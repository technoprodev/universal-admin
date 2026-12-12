// The SQL that changes a table's structure, in each database's own words.
// The Structure page shows it before running it through the query page's
// path, so the database checks the account's rights as for any query.

// types are the column types offered for each database, the common ones
// first; anything else can be typed by hand.
export const types = {
  sqlite: ['TEXT', 'INTEGER', 'REAL', 'NUMERIC', 'BOOLEAN', 'DATE', 'DATETIME', 'BLOB'],
  mysql: ['VARCHAR(255)', 'TEXT', 'INT', 'BIGINT', 'DECIMAL(12,2)', 'DOUBLE', 'BOOLEAN', 'DATE', 'DATETIME', 'TIME', 'JSON'],
  postgres: ['varchar(255)', 'text', 'integer', 'bigint', 'numeric(12,2)', 'double precision', 'boolean', 'date', 'timestamp', 'timestamptz', 'time', 'jsonb', 'uuid'],
  sqlserver: ['nvarchar(255)', 'nvarchar(max)', 'int', 'bigint', 'decimal(12,2)', 'float', 'bit', 'date', 'datetime2', 'time', 'uniqueidentifier'],
}

// quote writes a name the way the database quotes names.
export function quote(driver, name) {
  if (driver === 'mysql') return '`' + name.replaceAll('`', '``') + '`'
  if (driver === 'sqlserver') return '[' + name.replaceAll(']', ']]') + ']'
  return '"' + name.replaceAll('"', '""') + '"'
}

const str = (s) => "N'" + s.replaceAll("'", "''") + "'" // SQL Server's sp_rename takes names as strings

export function addColumn(driver, table, { name, type, nullable = true, dflt = '' }) {
  const word = driver === 'sqlserver' ? 'ADD' : 'ADD COLUMN'
  let sql = `ALTER TABLE ${quote(driver, table)} ${word} ${quote(driver, name)} ${type}`
  if (!nullable) sql += ' NOT NULL'
  if (dflt.trim()) sql += ` DEFAULT ${dflt.trim()}`
  return sql + ';'
}

export function renameColumn(driver, table, from, to) {
  if (driver === 'sqlserver') return `EXEC sp_rename ${str(table + '.' + from)}, ${str(to)}, N'COLUMN';`
  return `ALTER TABLE ${quote(driver, table)} RENAME COLUMN ${quote(driver, from)} TO ${quote(driver, to)};`
}

// changeType changes a column's type. keep is what MySQL's MODIFY would
// otherwise drop: { nullable, dflt (as SQL), extra (AUTO_INCREMENT),
// comment }. SQLite can't change a type in place; null for it.
export function changeType(driver, table, name, type, keep = {}) {
  const t = quote(driver, table)
  const c = quote(driver, name)
  const nullability = keep.nullable === false ? ' NOT NULL' : ' NULL'
  switch (driver) {
    case 'postgres':
      return `ALTER TABLE ${t} ALTER COLUMN ${c} TYPE ${type} USING ${c}::${type};`
    case 'sqlserver':
      return `ALTER TABLE ${t} ALTER COLUMN ${c} ${type}${nullability};`
    case 'mysql': {
      let sql = `ALTER TABLE ${t} MODIFY COLUMN ${c} ${type}${nullability}`
      if (keep.dflt) sql += ` DEFAULT ${keep.dflt}`
      if (keep.extra) sql += ` ${keep.extra}`
      if (keep.comment) sql += ` COMMENT '${keep.comment.replaceAll("'", "''")}'`
      return sql + ';'
    }
  }
  return null
}

// mysqlKeep reads what MySQL's MODIFY must restate from a column's row in
// information_schema.COLUMNS: its default (an expression stays one, a value
// is quoted), AUTO_INCREMENT and its comment.
export function mysqlKeep(row, nullable) {
  const keep = { nullable }
  const d = row.COLUMN_DEFAULT ?? row.column_default
  const extra = String(row.EXTRA ?? row.extra ?? '')
  if (d !== null && d !== undefined) keep.dflt = /DEFAULT_GENERATED/i.test(extra) || /^-?\d+(\.\d+)?$/.test(String(d)) ? String(d) : "'" + String(d).replaceAll("'", "''") + "'"
  if (/auto_increment/i.test(extra)) keep.extra = 'AUTO_INCREMENT'
  const comment = row.COLUMN_COMMENT ?? row.column_comment
  if (comment) keep.comment = String(comment)
  return keep
}

export function dropColumn(driver, table, name) {
  const t = quote(driver, table)
  if (driver === 'sqlserver') {
    // SQL Server keeps a column's default as a constraint of its own, which
    // has to go first.
    return [
      `DECLARE @df sysname = (SELECT dc.name FROM sys.default_constraints dc JOIN sys.columns c ON c.default_object_id = dc.object_id WHERE c.object_id = OBJECT_ID(${str(t)}) AND c.name = ${str(name)});`,
      `DECLARE @drop nvarchar(max) = N'ALTER TABLE ${t.replaceAll("'", "''")} DROP CONSTRAINT ' + QUOTENAME(@df);`,
      `IF @df IS NOT NULL EXEC sp_executesql @drop;`,
      `ALTER TABLE ${t} DROP COLUMN ${quote(driver, name)};`,
    ].join('\n')
  }
  return `ALTER TABLE ${t} DROP COLUMN ${quote(driver, name)};`
}

// indexName is a name for a new index: the table and its columns.
export function indexName(table, columns, unique) {
  return [table, ...columns].join('_').slice(0, 50) + (unique ? '_unique' : '_index')
}

export function addIndex(driver, table, { name, columns, unique = false }) {
  return `CREATE ${unique ? 'UNIQUE ' : ''}INDEX ${quote(driver, name)} ON ${quote(driver, table)} (${columns.map((c) => quote(driver, c)).join(', ')});`
}

export function dropIndex(driver, table, name) {
  if (driver === 'mysql' || driver === 'sqlserver') return `DROP INDEX ${quote(driver, name)} ON ${quote(driver, table)};`
  return `DROP INDEX ${quote(driver, name)};`
}

// A new table gets a key that counts up by itself, and with timestamps the
// created_at and updated_at columns the admin fills in.
const keys = {
  sqlite: 'INTEGER PRIMARY KEY',
  mysql: 'BIGINT AUTO_INCREMENT PRIMARY KEY',
  postgres: 'bigint GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY',
  sqlserver: 'BIGINT IDENTITY(1,1) PRIMARY KEY',
}
const stamps = { sqlite: 'DATETIME', mysql: 'DATETIME', postgres: 'timestamp', sqlserver: 'datetime2' }

export function newTable(driver, name, { timestamps = true } = {}) {
  const cols = [`  ${quote(driver, 'id')} ${keys[driver]}`]
  if (timestamps) for (const c of ['created_at', 'updated_at']) cols.push(`  ${quote(driver, c)} ${stamps[driver]} NOT NULL DEFAULT CURRENT_TIMESTAMP`)
  return `CREATE TABLE ${quote(driver, name)} (\n${cols.join(',\n')}\n);`
}

export function renameTable(driver, from, to) {
  if (driver === 'sqlserver') return `EXEC sp_rename ${str(from)}, ${str(to)};`
  return `ALTER TABLE ${quote(driver, from)} RENAME TO ${quote(driver, to)};`
}

export function dropTable(driver, name) {
  return `DROP TABLE ${quote(driver, name)};`
}

// goodName says what's wrong with a new table or column name, or '' when
// it's fine: letters, digits and underscores keep it easy to type in SQL.
export function goodName(name) {
  if (!name.trim()) return 'Type a name.'
  if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(name)) return 'Use letters, digits and underscores, starting with a letter.'
  return ''
}
