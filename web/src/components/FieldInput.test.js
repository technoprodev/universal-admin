import { test, expect, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import FieldInput from './FieldInput.vue'
import { customers, statusColumn, roleColumn } from '../test/fixtures.js'

vi.mock('../api.js', () => ({ api: { options: vi.fn() } }))

const column = (name) => customers.columns.find((c) => c.name === name)
const field = (col, modelValue = null) => mount(FieldInput, { props: { table: 'customers', column: col, modelValue, id: 'in' } })
const emitted = (w) => w.emitted('update:modelValue').at(-1)[0]

// What a form sends must be what the API takes (see the contract): whole
// numbers as numbers, decimals as text, datetimes as "2006-01-02 15:04:05".

test('whole numbers are sent as numbers, decimals as text', async () => {
  const total = field(column('total'))
  await total.find('input').setValue('0.10')
  expect(emitted(total)).toBe('0.10')

  const id = field({ ...column('id'), readonly: false })
  await id.find('input').setValue('42')
  expect(emitted(id)).toBe(42)
})

test('emptying a field that can be empty sends null', async () => {
  const w = field(column('total'), '5')
  await w.find('input').setValue('')
  expect(emitted(w)).toBe(null)
})

test('datetimes convert between the browser and the API', async () => {
  const w = field(column('seen_at'), '2024-12-31 23:59:00')
  expect(w.find('input').element.value).toBe('2024-12-31T23:59')
  await w.find('input').setValue('2025-01-02T08:30')
  expect(emitted(w)).toBe('2025-01-02 08:30:00')
})

test('a choice is sent with its own type: 1 stays a number', async () => {
  const w = field(roleColumn)
  await w.find('select').setValue('1')
  expect(emitted(w)).toBe(1)
})

test('a column that can\'t be empty offers no "None"', () => {
  const options = field(statusColumn, 'active').findAll('option').map((o) => o.text())
  expect(options).toEqual(['Active', 'Banned'])
  expect(field(roleColumn, 1).findAll('option').map((o) => o.text())).toContain('None')
})

test('yes/no is a switch', async () => {
  const w = field(column('vip'), false)
  await w.find('input[type=checkbox]').setValue(true)
  expect(emitted(w)).toBe(true)
})

test('a field error is shown and tied to the input', () => {
  const w = mount(FieldInput, { props: { table: 'customers', column: column('email'), modelValue: '', id: 'in-email', error: 'is required' } })
  expect(w.find('.error-message').text()).toBe('is required')
  expect(w.find('input').attributes('aria-invalid')).toBe('true')
  expect(w.find('input').attributes('aria-describedby')).toBe('in-email-error')
})

test('read-only columns are plain text, not a greyed-out box', () => {
  const w = field(column('id'), 1)
  expect(w.find('input').exists()).toBe(false)
  expect(w.find('[data-readonly]').text()).toBe('1')
})

test('an empty date waits as "Not set" until clicked', async () => {
  const w = field({ ...column('joined_on'), readonly: false }, null)
  expect(w.find('input').exists()).toBe(false)
  expect(w.find('button').text()).toBe('Not set')
  expect(w.find('button svg').exists()).toBe(true)
  await w.find('button').trigger('click')
  expect(w.find('input[type=date]').exists()).toBe(true)
})

test('JSON is checked as you type', () => {
  const json = { name: 'meta', label: 'Meta', type: 'json', widget: 'json', filter: 'none', required: false, readonly: false, nullable: true }
  expect(field(json, '{"a": 1').text()).toContain('Not valid JSON')
  expect(field(json, '{"a": 1}').text()).toContain('Format')
  expect(field({ ...json, readonly: true }, '{"plan": "gold", "seats": 3}').findAll('dt').map((d) => d.text())).toEqual(['plan', 'seats'])
})
