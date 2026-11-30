import { test, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import DataTable from './DataTable.vue'
import { testRouter } from '../test/router.js'
import { customers, customerRows } from '../test/fixtures.js'

const columns = customers.list_columns.map((n) => ({ key: n, ...customers.columns.find((c) => c.name === n) }))
const table = (props = {}) =>
  mount(DataTable, {
    props: { columns, rows: customerRows.rows, sort: { column: 'id', desc: true }, label: 'Customers', ...props },
    global: { plugins: [testRouter()] },
  })

test('rows show values as people read them', () => {
  const cells = table().findAll('tbody tr')[0].findAll('td').map((td) => td.text())
  expect(cells).toEqual(['1', 'ana@x.com', 'Downtown', 'Active', 'Yes'])
})

test('a header click sorts, and a second click reverses', async () => {
  const w = table()
  await w.findAll('thead button')[1].trigger('click')
  expect(w.emitted('sort')[0][0]).toEqual({ column: 'email', desc: false })
  await w.findAll('thead button')[0].trigger('click')
  expect(w.emitted('sort')[1][0]).toEqual({ column: 'id', desc: false })
  expect(w.find('thead button[aria-sort="descending"]').text()).toBe('ID')
})

test('rows can be picked one by one or all at once', async () => {
  const w = table({ selectable: true, selected: new Set([1]) })
  expect(w.find('tbody input[aria-label="Select row 1"]').element.checked).toBe(true)
  await w.find('tbody input[aria-label="Select row 3"]').trigger('change')
  expect(w.emitted('toggle')[0][0]).toBe(3)
  await w.find('thead input').trigger('change')
  expect(w.emitted('toggle-all')[0][0]).toBe(true)
})

test('on a phone each cell carries its column name', () => {
  const labels = table().findAll('tbody tr')[0].findAll('td').map((td) => td.attributes('data-label') ?? '')
  expect(labels).toEqual(['', 'Email', 'Outlet', 'Status', 'Vip'])
})

test('only a table too wide for a phone turns into cards there', () => {
  expect(table().find('table').classes()).toContain('table-stack-sm')
  expect(table({ columns: columns.slice(0, 1) }).find('table').classes()).not.toContain('table-stack-sm')
})
