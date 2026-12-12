import { describe, test, expect } from 'vitest'
import { readSort, writeSort, readFilters, activeFilters, optionLabel, shortText, singular, rowsWords, bytesWords, parseCSV, polyTable } from './format.js'
import { statusColumn, roleColumn } from './test/fixtures.js'

describe('list state in the URL', () => {
  test('sort round-trips through ?s=', () => {
    expect(readSort('-joined_on')).toEqual({ column: 'joined_on', desc: true })
    expect(readSort('email')).toEqual({ column: 'email', desc: false })
    expect(readSort(undefined)).toBe(null)
    expect(writeSort({ column: 'joined_on', desc: true })).toBe('-joined_on')
    expect(writeSort(null)).toBe(undefined)
  })

  test('filters survive a broken or hand-edited URL', () => {
    expect(readFilters('{"status":["active"]}')).toEqual({ status: ['active'] })
    expect(readFilters('not json')).toEqual({})
    expect(readFilters('[1,2]')).toEqual({})
    expect(readFilters(undefined)).toEqual({})
  })

  test('empty filters are dropped before they reach the URL', () => {
    const f = activeFilters({ email: '', status: [], age: { min: '', max: undefined }, outlet_id: [null], vip: false, joined_on: { min: '2024-01-01' } })
    expect(f).toEqual({ outlet_id: [null], vip: false, joined_on: { min: '2024-01-01' } })
  })
})

test('enum values read as their labels, whatever their type', () => {
  expect(optionLabel(statusColumn, 'banned')).toBe('Banned')
  expect(optionLabel(roleColumn, 1)).toBe('Admin')
  expect(optionLabel(roleColumn, '2')).toBe('Staff')
  expect(optionLabel(roleColumn, 9)).toBe('9')
})

test('long text is cut with an ellipsis', () => {
  expect(shortText('a'.repeat(200), 10)).toBe('aaaaaaaaa…')
  expect(shortText('short')).toBe('short')
})

test('one of a label, leaving a part in brackets alone', () => {
  expect(singular('Projects')).toBe('Project')
  expect(singular('Categories')).toBe('Category')
  expect(singular('Address')).toBe('Address')
  expect(singular('Projects (Owner)')).toBe('Project (Owner)')
  expect(singular('Project members')).toBe('Project member')
})

test('table sizes in words', () => {
  expect(rowsWords({ rows: 1, estimated: false })).toBe('1 row')
  expect(rowsWords({ rows: 1234, estimated: false })).toBe('1,234 rows')
  expect(rowsWords({ rows: 1234567, estimated: true })).toBe('about 1.2M rows')
  expect(bytesWords(0)).toBe('')
  expect(bytesWords(512)).toBe('512 bytes')
  expect(bytesWords(5 * 1024 * 1024)).toBe('5.0 MB')
  expect(bytesWords(340 * 1024 * 1024)).toBe('340 MB')
})

test('CSV as spreadsheets write it', () => {
  expect(parseCSV('\uFEFFname,city\r\nMall,"Jakarta, South"\r\n\r\n"Say ""hi""","two\nlines"\n')).toEqual([
    ['name', 'city'],
    ['Mall', 'Jakarta, South'],
    ['Say "hi"', 'two\nlines'],
  ])
  expect(parseCSV('a,b\n1,')).toEqual([['a', 'b'], ['1', '']])
})

test('a polymorphic type names its table: Rails and Laravel class names, plurals, namespaces', () => {
  const tables = ['reviews', 'order_items', 'people', 'categories', 'boxes', 'users', 'admin_reports', 'posts'].map((name) => ({ name, label: name }))
  const t = (type) => polyTable(type, tables)?.name ?? null
  expect(t('Review')).toBe('reviews')
  expect(t('OrderItem')).toBe('order_items')
  expect(t('Person')).toBe('people')
  expect(t('Category')).toBe('categories')
  expect(t('Box')).toBe('boxes')
  expect(t('Admin::User')).toBe('users') // Rails: a module's model keeps its own table
  expect(t('Admin::Report')).toBe('admin_reports') // unless the module prefixes it
  expect(t('App\\Models\\Post')).toBe('posts') // Laravel
  expect(t('post')).toBe('posts') // a Laravel morph map alias
  expect(t('Nothing')).toBe(null)
  expect(t(null)).toBe(null)
})
