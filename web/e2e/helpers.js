import { expect } from '@playwright/test'

// watch collects every script error and failed request a page shows, so a
// test can end with expect(errors).toEqual([]). Requests a test expects to
// fail (a 400 for a form left empty on purpose) are passed in allow.
export function watch(page, allow = []) {
  const errors = []
  page.on('pageerror', (e) => errors.push('script error: ' + e.message))
  // Vue catches an error while drawing a page and only reports it here: a
  // page that breaks that way shows up blank, with no script error.
  page.on('console', (m) => {
    if (m.type() === 'error' && !m.text().startsWith('Failed to load resource')) errors.push('console error: ' + m.text())
  })
  page.on('response', (r) => {
    if (r.status() >= 400 && !allow.some((a) => r.url().includes(a))) errors.push(`${r.status()} ${r.request().method()} ${r.url()}`)
  })
  return errors
}

// login opens the app. The test shop is SQLite, where nobody logs in.
export async function login(page) {
  await page.goto('')
  await expect(page.getByRole('navigation', { name: 'Tables', includeHidden: true })).toBeAttached()
}

// expectRealPage fails on the app's "not found" pages and error boxes.
export async function expectRealPage(page, where) {
  await expect(page.locator('[data-not-found]'), where).toHaveCount(0)
  await expect(page.locator('main .bg-red-light-1'), where).toHaveCount(0)
  // Nothing may push the page wider than the screen (a long name, a table).
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
  expect(overflow, `${where} scrolls sideways by ${overflow}px`).toBeLessThanOrEqual(0)
}
