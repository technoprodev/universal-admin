import { test, expect } from 'vitest'
import { formatDate, formatTime, formatDateTime, relativeTime, exactTime } from './time.js'

test('one date format everywhere', () => {
  expect(formatDate('2026-11-20')).toBe('20 Nov 2026')
  expect(formatTime('18:30:00')).toBe('18:30')
  expect(formatTime('18:30:16')).toBe('18:30:16')
  expect(formatDateTime('2026-11-20 18:30:16', 'UTC')).toBe('20 Nov 2026, 18:30')
  expect(formatDateTime('2026-11-20 18:30:16', 'Asia/Jakarta')).toBe('21 Nov 2026, 01:30')
})

test('recent times read as how long ago, old ones as the date', () => {
  const now = Date.UTC(2026, 10, 20, 18, 30, 0)
  expect(relativeTime('2026-11-20 18:29:50', now)).toBe('just now')
  expect(relativeTime('2026-11-20 18:25:00', now)).toBe('5 minutes ago')
  expect(relativeTime('2026-11-20 15:30:00', now)).toBe('3 hours ago')
  expect(relativeTime('2026-11-23 18:30:00', now)).toBe('in 3 days')
  expect(relativeTime('2026-09-01 10:00:00', now)).toBe(null)
})

test('the hover says the exact time and its zone', () => {
  expect(exactTime('2026-11-20 18:30:16')).toMatch(/^20 Nov 2026, 18:30:16 UTC/)
})
