import Ajv2020 from 'ajv/dist/2020.js'
import { expect } from 'vitest'
import contract from '../../../internal/api/contract.json'

// The same contract the Go tests hold the server to. Fake API answers in
// these tests must match it, so they look exactly like the real ones.
const ajv = new Ajv2020({ allErrors: true, strict: false })
ajv.addSchema(contract, 'contract')

export function expectContract(def, data) {
  const validate = ajv.getSchema(`contract#/$defs/${def}`)
  if (!validate) throw new Error(`contract.json has no $defs/${def}`)
  const ok = validate(data)
  expect(ok, `${def} breaks the contract:\n${ajv.errorsText(validate.errors, { separator: '\n' })}`).toBe(true)
  return data
}
