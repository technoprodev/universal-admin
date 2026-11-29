import { test, expect } from 'vitest'
import { rightsLines, list, editable, draftOf, changesOf, changeWords, newPassword } from './people.js'
import { expectContract } from './test/contract.js'

const none = { view: false, add: false, edit: false, delete: false }
const r = (over) => ({ ...none, ...over })
const acct = (over) => ({ name: 'ana', can_login: true, superuser: false, manages: false, every: r(), tables: {}, columns: {}, elsewhere: [], ...over })

test('names are listed the way people write them', () => {
  expect([list([]), list(['A']), list(['A', 'B']), list(['A', 'B', 'C'])]).toEqual(['', 'A', 'A and B', 'A, B and C'])
})

test("an account's rights read as plain sentences", () => {
  const ana = acct({
    tables: { customers: r({ view: true, edit: true }), outlets: r({ view: true }), orders: r({ add: true }) },
    columns: { orders: { notes: r({ edit: true }), total: r({ view: true }) }, customers: { email: r({ edit: true }) } },
  })
  expectContract('people', { accounts: [ana] })
  const label = (t) => t[0].toUpperCase() + t.slice(1)
  expect(rightsLines(ana, label, (t, c) => label(c))).toEqual([
    'Can view Customers and Outlets',
    'Can add to Orders',
    'Can edit Customers',
    'Can view only Total in Orders', // customers.email is covered: Customers can be edited whole
    'Can edit only Notes in Orders',
  ])
})

test('rights on the same tables share a line, and all tables read as every table', () => {
  const all = { view: true, add: true, edit: true, delete: true }
  const owner = acct({ tables: { orders: r(all), customers: r(all), outlets: r({ view: true }) } })
  expect(rightsLines(owner, (t) => t, undefined, ['orders', 'customers', 'outlets'])).toEqual(['Can view every table', 'Can add, edit and delete from customers and orders'])
  expect(rightsLines(acct({ tables: { orders: r(all) } }), (t) => t, undefined, ['orders'])).toEqual(['Can view, add, edit and delete from every table'])
})

test('the whole database, superusers, and nothing at all', () => {
  expect(rightsLines(acct({ every: r({ view: true }), manages: true }))).toEqual(['Can view every table', 'Can create accounts and give rights'])
  expect(rightsLines(acct({ superuser: true }))).toEqual(['Can do everything, in every database, and manage accounts.'])
  expect(rightsLines(acct())).toEqual(['No rights in this database'])
})

test('the page changes only plain accounts, never yourself or a superuser', () => {
  expect(editable(acct(), 'eve')).toBe(true)
  expect(editable(acct(), 'ana')).toBe(false)
  expect(editable(acct({ superuser: true }), 'eve')).toBe(false)
  expect(editable(acct({ can_login: false }), 'eve')).toBe(false)
  expect(editable(acct({ name: 'ana@10.0.0.%' }), 'eve')).toBe(false)
})

test('only what the editor changed is sent, and said in words', () => {
  const tables = [
    { name: 'orders', columns: [{ name: 'total' }] },
    { name: 'customers', columns: [{ name: 'email' }] },
  ]
  const before = draftOf(acct({ tables: { customers: r({ view: true, delete: true }) } }), tables)
  const after = JSON.parse(JSON.stringify(before))
  after.tables.orders.view = true
  after.tables.orders.edit = true
  after.tables.customers.delete = false
  after.columns.orders.total.view = true
  after.every.add = true
  const changes = changesOf(before, after)
  expect(Object.keys(changes.tables)).toEqual(['orders', 'customers'])
  expectContract('accountChange', changes)
  expect(changeWords(before, changes)).toEqual(['Give: add to every table, those made later too, view orders, edit orders, view total in orders', 'Take away: delete from customers'])
  expect(newPassword()).toMatch(/^[a-zA-Z2-9]{16}$/)
})
