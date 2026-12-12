import { test, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import RelationPicker from './RelationPicker.vue'
import { api } from '../api.js'
import { outletColumn, outletOptions } from '../test/fixtures.js'
import { expectContract } from '../test/contract.js'

vi.mock('../api.js', () => ({ api: { options: vi.fn() } }))

beforeEach(() => {
  api.options.mockReset()
  api.options.mockImplementation(async (table, column, { q, ids } = {}) => {
    let options = outletOptions.options
    if (ids) options = options.filter((o) => ids.map(String).includes(String(o.value)))
    if (q) options = options.filter((o) => o.label.toLowerCase().includes(q.toLowerCase()))
    return expectContract('optionsResult', { options, more: false })
  })
})

const picker = (props) => mount(RelationPicker, { props: { table: 'customers', column: outletColumn, ...props }, attachTo: document.body })
// Each option's name, without the key beside it.
const shown = (w) => w.findAll('[role=option]').map((o) => o.findAll('span')[1].text())
const keys = (w) => w.findAll('[role=option]').map((o) => o.find('[data-mono]').text())

test('a small table loads once and filters as you type', async () => {
  const w = picker({ modelValue: null })
  await w.find('input').trigger('focus')
  await flushPromises()
  expect(shown(w)).toEqual(['Airport', 'Downtown', 'Harbor'])
  await w.find('input').setValue('har')
  expect(shown(w)).toEqual(['Harbor'])
  expect(api.options).toHaveBeenCalledTimes(1) // filtered locally, no second request
  w.unmount()
})

test('Enter picks the highlighted row, and the field then shows its name', async () => {
  const w = picker({ modelValue: null })
  await w.find('input').trigger('focus')
  await flushPromises()
  await w.find('input').setValue('down')
  await w.find('input').trigger('keydown', { key: 'Enter' })
  expect(w.emitted('update:modelValue').at(-1)[0]).toBe(1)
  await w.setProps({ modelValue: 1 })
  expect(w.find('input').element.value).toBe('Downtown')
  w.unmount()
})

test('a value already set is named without opening the list, and asked for once', async () => {
  // A table these tests haven't used yet, so its names aren't remembered.
  const first = picker({ table: 'orders', modelValue: 3 })
  await flushPromises()
  expect(api.options).toHaveBeenCalledWith('orders', 'outlet_id', { ids: [3] })
  expect(first.find('input').element.value).toBe('Harbor')
  first.unmount()

  const again = picker({ table: 'orders', modelValue: 3 })
  await flushPromises()
  expect(api.options).toHaveBeenCalledTimes(1) // remembered from the first time
  expect(again.find('input').element.value).toBe('Harbor')
  again.unmount()
})

test('each row shows its key beside its name, so two rows with one name can be told apart', async () => {
  api.options.mockImplementation(async () => expectContract('optionsResult', { options: [{ value: 7, label: 'Ingrid Hansen' }, { value: 12, label: 'Ingrid Hansen' }], more: false }))
  const w = picker({ table: 'twins', modelValue: null })
  await w.find('input').trigger('focus')
  await flushPromises()
  expect(shown(w)).toEqual(['Ingrid Hansen', 'Ingrid Hansen'])
  expect(keys(w)).toEqual(['#7', '#12'])
  await w.find('input').setValue('12')
  expect(keys(w)).toEqual(['#12']) // the exact key finds its row
  await w.findAll('[role=option]')[0].trigger('click')
  await w.setProps({ modelValue: 12 })
  expect(w.find('input').element.value).toBe('Ingrid Hansen')
  expect(w.find('[data-mono]').text()).toBe('#12') // still visible once picked
  w.unmount()
})

test('a filter picks several, including "None"', async () => {
  const w = picker({ modelValue: [], multiple: true, allowNone: true })
  await w.find('input').trigger('focus')
  await flushPromises()
  expect(shown(w)[0]).toBe('None')
  await w.findAll('[role=option]')[0].trigger('click')
  expect(w.emitted('update:modelValue').at(-1)[0]).toEqual([null])
  await w.setProps({ modelValue: [null] })
  await w.findAll('[role=option]')[1].trigger('click')
  expect(w.emitted('update:modelValue').at(-1)[0]).toEqual([null, 2])
  await w.setProps({ modelValue: [null, 2] })
  expect(w.findAll('button[aria-label^="Remove"]').map((b) => b.attributes('aria-label'))).toEqual(['Remove None', 'Remove Airport'])
  w.unmount()
})

test('a big table is searched on the server', async () => {
  api.options.mockImplementation(async (table, column, { q } = {}) => {
    const options = q ? [{ value: 90, label: 'Harbor 90' }] : outletOptions.options
    return expectContract('optionsResult', { options, more: !q })
  })
  vi.useFakeTimers()
  const w = picker({ modelValue: null })
  await w.find('input').trigger('focus')
  await flushPromises()
  await w.find('input').setValue('harbor 9')
  await vi.advanceTimersByTimeAsync(250)
  await flushPromises()
  expect(api.options).toHaveBeenLastCalledWith('customers', 'outlet_id', { q: 'harbor 9' })
  expect(shown(w)).toEqual(['Harbor 90'])
  vi.useRealTimers()
  w.unmount()
})
