import { test, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import CellValue from './CellValue.vue'
import { testRouter } from '../test/router.js'
import { outletColumn, statusColumn, customers } from '../test/fixtures.js'

const cell = (props) => mount(CellValue, { props, global: { plugins: [testRouter()] } })
const column = (name) => customers.columns.find((c) => c.name === name)

test('a relation links to the row it points at, by name', async () => {
  const w = cell({ col: outletColumn, value: 1, label: 'Downtown', link: true })
  const a = w.find('a')
  // The link the "undefined" bug broke: it must name the target table.
  // ...and the page it's clicked on, so the record's back link returns there.
  expect(a.attributes('href')).toBe('/t/outlets/r/1?from=%2F')
  expect(a.text()).toBe('Downtown')
})

test('a relation without a known name shows its id, and no link when asked not to', () => {
  const w = cell({ col: outletColumn, value: 7 })
  expect(w.find('a').exists()).toBe(false)
  expect(w.text()).toBe('7')
})

test('empty, yes/no and enum values read as words', () => {
  expect(cell({ col: outletColumn, value: null }).text()).toBe('—')
  expect(cell({ col: column('vip'), value: true }).text()).toBe('Yes')
  expect(cell({ col: column('vip'), value: false }).text()).toBe('No')
  expect(cell({ col: statusColumn, value: 'banned' }).text()).toBe('Banned')
})

test('long text is shortened in a list', () => {
  expect(cell({ col: column('notes'), value: 'x'.repeat(300) }).text().length).toBe(120)
})
