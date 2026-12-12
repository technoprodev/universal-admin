import { test, expect } from 'vitest'
import { statements, statementAt, schemaForAI, suggest, writeFor } from './sql.js'

const texts = (script) => statements(script).map((s) => s.text)

test('a script splits at semicolons', () => {
  expect(texts('select 1; select 2;\n\nupdate t set a = 1')).toEqual(['select 1', 'select 2', 'update t set a = 1'])
})

test("a semicolon in a string, an identifier or a comment doesn't split", () => {
  expect(texts(`select 'a;b', "c;d", \`e;f\`; select 'it''s; fine'`)).toEqual([`select 'a;b', "c;d", \`e;f\``, `select 'it''s; fine'`])
  expect(texts('select 1 -- note; not a split\n; select 2 /* also; not */')).toEqual(['select 1 -- note; not a split', 'select 2 /* also; not */'])
})

test('a Postgres function body stays whole', () => {
  const fn = `create function f() returns int as $$ begin return 1; end; $$ language plpgsql`
  expect(texts(`${fn}; select f()`)).toEqual([fn, 'select f()'])
  expect(texts(`do $body$ begin perform 1; end $body$; select 2`)).toEqual(['do $body$ begin perform 1; end $body$', 'select 2'])
})

test('empty statements and comment-only lines are skipped', () => {
  expect(texts(';;  ;\n-- just a note\n;select 1;')).toEqual(['select 1'])
})

test('the cursor picks the statement it is in', () => {
  const script = 'select 1;\nselect 2;\n\nselect 3'
  expect(statementAt(script, 2).text).toBe('select 1')
  expect(statementAt(script, script.indexOf('select 2') + 3).text).toBe('select 2')
  expect(statementAt(script, script.length).text).toBe('select 3')
  // Right after a ; is still that statement, as in most SQL tools.
  expect(statementAt(script, script.indexOf(';') + 1).text).toBe('select 1')
})

test('a selection runs exactly what is selected', () => {
  const script = 'select 1;\nselect 2 from t where id = 5;'
  const from = script.indexOf('select 2')
  expect(statementAt(script, from, script.length).text).toBe('select 2 from t where id = 5')
})

test('nothing to run gives null', () => {
  expect(statementAt('   \n-- only a note', 3)).toBe(null)
})

const shop = {
  tables: [
    { name: 'customers', columns: [{ name: 'id' }, { name: 'email' }, { name: 'outlet_id' }, { name: 'created_at' }] },
    { name: 'customer_tags', columns: [{ name: 'customer_id' }, { name: 'tag_id' }] },
    { name: 'orders', columns: [{ name: 'id' }, { name: 'customer_id' }, { name: 'total' }, { name: 'created_at' }] },
  ],
}
const names = (r) => r.items.map((i) => i.name).join(',')
const at = (script) => {
  const cursor = script.indexOf('|')
  return suggest(script.replace('|', ''), cursor, shop)
}

test('after FROM or JOIN, the tables that start with what is typed', () => {
  expect(names(at('SELECT * FROM cus|'))).toBe('customers,customer_tags')
  expect(names(at('SELECT * FROM orders o JOIN cu|'))).toBe('customers,customer_tags')
})

test("after an alias or a table and a dot, that table's columns", () => {
  expect(names(at('SELECT o.| FROM orders o'))).toBe('id,customer_id,total,created_at')
  expect(names(at('SELECT o.cu| FROM orders o'))).toBe('customer_id')
  expect(names(at('SELECT customers.em| FROM customers'))).toBe('email')
  expect(names(at('SELECT x.| FROM orders o'))).toBe('')
})

test('elsewhere, the columns of the tables the statement names, then tables', () => {
  expect(names(at('SELECT cr| FROM orders'))).toBe('created_at')
  expect(names(at('SELECT * FROM orders WHERE cu|'))).toBe('customer_id,customers,customer_tags')
})

test('while the statement names no table, a typed word finds columns of every table', () => {
  expect(names(at('SELECT em|'))).toBe('email')
  expect(at('SELECT cr|').items[0]).toEqual({ name: 'created_at', kind: 'column', of: '2 tables' })
})

test('asked for (Ctrl+Space) with nothing typed: the named tables\' columns, or the tables after FROM', () => {
  const ask = (script) => suggest(script.replace('|', ''), script.indexOf('|'), shop, 8, true)
  expect(names(ask('SELECT | FROM orders'))).toBe('id,customer_id,total,created_at,customers,customer_tags,orders')
  expect(names(ask('SELECT * FROM |'))).toBe('customers,customer_tags,orders')
  expect(names(at('SELECT | FROM orders'))).toBe('') // not unasked
})

test('nothing inside a string or a comment, or for a finished word', () => {
  expect(names(at("SELECT * FROM orders WHERE note = 'cu|"))).toBe('')
  expect(names(at('-- cu|'))).toBe('')
  expect(names(at('SELECT total| FROM orders'))).toBe('')
})

test('the range to replace covers the whole word around the cursor', () => {
  const r = at('SELECT * FROM cus|tom')
  expect([r.from, r.to]).toEqual([14, 20])
})

test('the schema for an AI names the engine, each visible column, links, choices and keys', () => {
  const schema = {
    tables: [
      {
        name: 'orders',
        comment: 'What people bought',
        primary_key: 'id',
        unique_together: [['outlet_id', 'number']],
        columns: [
          { name: 'id', type: 'int' },
          { name: 'outlet_id', type: 'int', relation: { table: 'outlets', key: 'id' }, required: true },
          { name: 'number', type: 'string' },
          { name: 'status', type: 'enum', options: [{ value: 'paid', label: 'Paid' }, 'refunded'], comment: 'set by the till' },
        ],
      },
    ],
  }
  expect(schemaForAI(schema, { driver: 'postgres', version: '16.4', name: 'shop' })).toBe(
    'Database: PostgreSQL 16.4 (shop). Write SQL for it.\n' +
      'Tables and columns I can see (hidden columns are left out):\n\n' +
      'orders -- What people bought\n' +
      '  id int, key\n' +
      '  outlet_id links to outlets.id, required\n' +
      '  number string\n' +
      '  status enum, one of: paid, refunded, -- set by the till\n' +
      '  unique together: outlet_id, number\n',
  )
})

test("a ready statement for a table, in its database's SQL", () => {
  const orders = { name: 'orders', primary_key: 'id', columns: [
    { name: 'id', type: 'int', readonly: true },
    { name: 'customer_id', type: 'relation' },
    { name: 'note', type: 'text', nullable: true },
    { name: 'paid', type: 'bool' },
  ] }
  expect(writeFor('select', orders, 'postgres')).toBe('SELECT "id", "customer_id", "note", "paid"\nFROM "orders"\nORDER BY "id" DESC\nLIMIT 100;')
  expect(writeFor('select', orders, 'sqlserver')).toBe('SELECT TOP 100 [id], [customer_id], [note], [paid]\nFROM [orders]\nORDER BY [id] DESC;')
  expect(writeFor('insert', orders, 'mysql')).toBe('INSERT INTO `orders` (`customer_id`, `note`, `paid`)\nVALUES (\n  0, -- customer_id\n  NULL, -- note\n  0 -- paid\n);')
  expect(writeFor('update', orders, 'postgres')).toBe('UPDATE "orders" SET\n  "customer_id" = 0,\n  "note" = NULL,\n  "paid" = FALSE\nWHERE "id" = 0;')
  expect(writeFor('delete', orders, 'sqlite')).toBe('DELETE FROM "orders"\nWHERE "id" = 0;')
})
