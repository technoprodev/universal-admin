import { describe, it, expect } from 'vitest'
import { withFrom, trail, backTo, keepTrail } from './back.js'

describe('the trail back', () => {
  it('puts the page a link is followed from first, and the pages behind it after, each once', () => {
    const list = '/t/tasks?q=x'
    const project = withFrom('/t/projects/r/1', list) + '&tab=tasks.project_id'
    expect(project).toBe('/t/projects/r/1?from=%2Ft%2Ftasks%3Fq%3Dx&tab=tasks.project_id')
    const task = withFrom('/t/tasks/r/5', project)
    expect(trail({ from: new URLSearchParams(task.split('?')[1]).getAll('from') })).toEqual(['/t/projects/r/1?tab=tasks.project_id', '/t/tasks?q=x'])
  })

  it('grows by one short piece per step, not by packing the trail again', () => {
    let here = '/t/orders'
    const sizes = []
    for (let id = 908; id < 920; id++) {
      here = withFrom(`/t/orders/r/${id}`, here)
      sizes.push(here.length)
    }
    const steps = sizes.slice(1).map((n, i) => n - sizes[i])
    expect(new Set(steps).size).toBe(1) // the same few characters each time
  })

  it('cuts the trail when a link leads to a page already in it, so Back never repeats', () => {
    const customer = withFrom('/t/customers/r/1', '/t/customers')
    const order = withFrom('/t/orders/r/7', customer + '&tab=orders.customer_id')
    const again = withFrom('/t/customers/r/1', order)
    expect(again).toBe('/t/customers/r/1?from=%2Ft%2Fcustomers')
    expect(withFrom('/t/orders/r/7', withFrom('/t/customers/r/1', withFrom('/t/orders/r/7', '/t/orders')))).toBe('/t/orders/r/7?from=%2Ft%2Forders')
  })

  it('goes back to the first page, which gets the rest of the trail', () => {
    const back = backTo(['/t/orders/r/910', '/t/orders/r/909', '/t/orders?s=total'], 'orders')
    expect(back.to).toBe('/t/orders/r/910?from=%2Ft%2Forders%2Fr%2F909&from=%2Ft%2Forders%3Fs%3Dtotal')
    expect(backTo([], 'orders').to).toBe('/t/orders')
  })

  it('keeps the trail on a new address, and never follows one to another site', () => {
    expect(keepTrail('/t/orders/r/12', { from: '/t/orders' })).toBe('/t/orders/r/12?from=%2Ft%2Forders')
    expect(trail({ from: ['//evil.example', 'https://x', '/t/a'] })).toEqual(['/t/a'])
  })
})
