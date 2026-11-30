import { test, expect } from 'vitest'
import { pins, isPinned, togglePin, visited } from './pins.js'

test('pins and recent tables are kept in this browser', () => {
  togglePin('orders')
  expect(isPinned('orders')).toBe(true)
  togglePin('orders')
  expect(isPinned('orders')).toBe(false)
  for (const t of ['a', 'b', 'c', 'd', 'e', 'f', 'b']) visited(t)
  expect(pins.recent).toEqual(['b', 'f', 'e', 'd', 'c'])
  expect(localStorage.getItem(Object.keys(localStorage).find((k) => k.startsWith('ua-tables:')))).toContain('"recent"')
})
