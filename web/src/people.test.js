import { test, expect } from 'vitest'
import { rightsLines, list } from './people.js'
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

test('the whole database, superusers, and nothing at all', () => {
  expect(rightsLines(acct({ every: r({ view: true }), manages: true }))).toEqual(['Can view every table', 'Can create accounts and give rights'])
  expect(rightsLines(acct({ superuser: true }))).toEqual(['Can do everything, in every database, and manage accounts.'])
  expect(rightsLines(acct())).toEqual(['No rights in this database'])
})
