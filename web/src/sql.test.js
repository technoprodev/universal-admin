import { test, expect } from 'vitest'
import { statements, statementAt } from './sql.js'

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
