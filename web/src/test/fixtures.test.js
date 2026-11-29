import { test } from 'vitest'
import { expectContract } from './contract.js'
import { model, customerRows, outletOptions } from './fixtures.js'

// If these fail, the fakes no longer look like the server: fix the fakes,
// or the contract if the API changed on purpose (and the Go side with it).
test('the fake shop follows the API contract', () => {
  expectContract('model', model)
  expectContract('listResult', customerRows)
  expectContract('optionsResult', outletOptions)
})
