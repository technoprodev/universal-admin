import { test, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import Login from './Login.vue'
import DatabasePicker from './DatabasePicker.vue'
import { api } from '../api.js'
import { state } from '../state.js'
import { testRouter } from '../test/router.js'
import { expectContract } from '../test/contract.js'

vi.mock('../api.js', () => ({ api: { login: vi.fn(), schema: vi.fn(), databases: vi.fn() } }))

const session = (over) =>
  expectContract('session', { login_required: true, asks: ['username', 'password'], user: null, app_name: 'Shop', query: 'read', picks: false, database: null, root: '/', ...over })

beforeEach(() => {
  api.login.mockReset()
  api.login.mockImplementation(async (body) => expectContract('loginResult', { user: body.username || 'ana' }))
  api.schema.mockResolvedValue({ tables: [], views: [] })
})

async function form(over) {
  state.session = session(over)
  const router = testRouter()
  await router.push('/login')
  return mount(Login, { global: { plugins: [router] } })
}

test('the login page asks only for what the connect URL leaves out', async () => {
  let w = await form({ asks: ['server', 'username', 'password'] })
  expect(w.findAll('input').map((i) => i.attributes('id'))).toEqual(['login-server', 'login-user', 'login-pass'])
  await w.find('#login-server').setValue('db.internal:5432')
  await w.find('#login-user').setValue('ana')
  await w.find('#login-pass').setValue('pw')
  await w.find('form').trigger('submit')
  await flushPromises()
  expect(api.login).toHaveBeenCalledWith({ server: 'db.internal:5432', username: 'ana', password: 'pw' })
  expectContract('loginRequest', api.login.mock.calls[0][0])

  w = await form({ asks: ['password'] })
  expect(w.findAll('input').map((i) => i.attributes('id'))).toEqual(['login-pass'])
  await w.find('#login-pass').setValue('pw')
  await w.find('form').trigger('submit')
  await flushPromises()
  expect(api.login).toHaveBeenLastCalledWith({ password: 'pw' })
})

test('the picker lists the databases, each at its own address', async () => {
  state.session = session({ picks: true, user: 'ana', root: '/admin/' })
  api.databases.mockResolvedValue(expectContract('databases', { databases: [{ name: 'shop', label: 'Main shop' }, { name: 'crm', label: 'crm' }] }))
  const w = mount(DatabasePicker)
  await flushPromises()
  const links = w.findAll('nav a')
  expect(links.map((a) => a.attributes('href'))).toEqual(['/admin/shop/', '/admin/crm/'])
  expect(links[0].text()).toContain('Main shop')
  expect(links[0].text()).toContain('shop')
})
