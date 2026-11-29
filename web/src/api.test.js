import { test, expect, vi, beforeEach } from 'vitest'
import { api, ApiError, whenLoggedOut } from './api.js'
import { expectContract } from './test/contract.js'

// What the app sends must be what the contract describes, since the Go tests
// hold the server to the same file.

let calls
function reply(status, body) {
  globalThis.fetch = vi.fn(async (url, init) => {
    calls.push({ url, ...init, body: init.body === undefined ? undefined : JSON.parse(init.body) })
    return { ok: status < 400, status, json: async () => body }
  })
}
beforeEach(() => {
  calls = []
})

test('a list request is a JSON POST the contract accepts', async () => {
  reply(200, { rows: [], total: 0, page: 1, per_page: 50 })
  await api.list('customers', { page: 2, per_page: 50, sort: { column: 'email', desc: true }, search: 'ana', filters: { outlet_id: [1, null], joined_on: { min: '2024-01-01' } } })
  const c = calls[0]
  expect(c.url).toBe('api/tables/customers/list')
  expect(c.method).toBe('POST')
  expect(c.headers['Content-Type']).toBe('application/json') // the server refuses writes without it
  expectContract('listRequest', c.body)
})

test('related lists send a parent, bulk sends ids and values', async () => {
  reply(200, { rows: [], total: 0, page: 1, per_page: 10 })
  await api.list('orders', { page: 1, per_page: 10, parent: { column: 'customer_id', value: 1 } })
  expectContract('listRequest', calls[0].body)

  reply(200, { affected: 2 })
  await api.bulkSet('customers', [1, 3], { status: 'banned' })
  await api.bulkDelete('customers', [1, 3])
  expect(calls.map((c) => c.url)).toEqual(['api/tables/orders/list', 'api/tables/customers/bulk', 'api/tables/customers/bulk'])
  expectContract('bulkRequest', calls[1].body)
  expectContract('bulkRequest', calls[2].body)
})

test('names in paths are escaped', async () => {
  reply(200, { options: [], more: false })
  await api.options('my table', 'a/b', { q: 'x y', ids: [1, 2] })
  expect(calls[0].url).toBe('api/tables/my%20table/columns/a%2Fb/options?q=x+y&ids=1%2C2')
  expect(calls[0].method).toBe('GET')
})

test('an error carries the server\'s message and field errors', async () => {
  reply(400, expectContract('error', { error: 'email is required', fields: { email: 'is required' } }))
  const err = await api.create('customers', {}).catch((e) => e)
  expect(err).toBeInstanceOf(ApiError)
  expect(err.message).toBe('email is required')
  expect(err.fields).toEqual({ email: 'is required' })
})

test('a 401 means the login ran out', async () => {
  const out = vi.fn()
  whenLoggedOut(out)
  reply(401, { error: 'log in first' })
  await api.schema().catch(() => {})
  expect(out).toHaveBeenCalledTimes(1)
  await api.login('a', 'b').catch(() => {}) // a wrong password is not "logged out"
  expect(out).toHaveBeenCalledTimes(1)
})

test('a server that is down gives a plain message', async () => {
  globalThis.fetch = vi.fn(async () => {
    throw new TypeError('Failed to fetch')
  })
  const err = await api.session().catch((e) => e)
  expect(err.message).toMatch(/Can't reach the server/)
})
