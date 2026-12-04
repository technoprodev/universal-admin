import { test, expect } from 'vitest'
import { whyNotInline } from './inline.js'

const t = { name: 'tasks', primary_key: 'id', permissions: { update: true } }
const col = (name, more = {}) => ({ key: name, name, label: name[0].toUpperCase() + name.slice(1).replace(/_/g, ' '), widget: 'text', type: 'string', ...more })

test('a double-click on a cell that cannot change says why', () => {
  expect(whyNotInline(t, col('title'))).toBe('')
  expect(whyNotInline(t, col('id', { readonly: true }))).toBe("Id is the row's key, so it can't be changed here.")
  expect(whyNotInline(t, col('created_at', { readonly: true, auto: 'create' }))).toBe("Created at is filled in automatically, so it can't be changed.")
  expect(whyNotInline(t, col('total', { readonly: true }))).toBe("Total can't be changed.")
  expect(whyNotInline(t, col('notes', { widget: 'textarea' }))).toBe("Notes is changed in the row's form: click the row to open it.")
})

test('in a list where nothing can change, a double-click says nothing', () => {
  expect(whyNotInline({ ...t, permissions: { update: false } }, col('created_at', { readonly: true, auto: 'create' }))).toBe('')
  expect(whyNotInline({ ...t, primary_key: '' }, col('title'))).toBe('')
})
