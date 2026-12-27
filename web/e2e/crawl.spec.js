import { test, expect } from '@playwright/test'
import { watch, login, expectRealPage } from './helpers.js'

// Visits every table and view, opens a record of each, follows every link to
// another record and opens every tab of linked rows. Nothing it reaches may
// be a "not found" page or throw an error. Read-only: it changes no data.
test('every table, record, link and tab opens a real page', async ({ page }) => {
  test.setTimeout(180_000)
  const errors = watch(page)
  await login(page)
  const schema = await (await page.request.get('api/schema')).json()

  const followed = new Set()
  async function followLinks(where) {
    const hrefs = await page.locator('main a[href^="/t/"]').evaluateAll((as) => as.map((a) => a.getAttribute('href')))
    for (const href of hrefs) {
      expect(href, `a link on ${where}`).not.toContain('undefined')
      if (followed.has(href)) continue
      followed.add(href)
      await page.goto(href)
      await expectRealPage(page, `${href}, linked from ${where}`)
    }
  }

  for (const t of schema.tables) {
    await page.goto(`t/${t.name}`)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(t.label)
    await expectRealPage(page, t.name)
    await expect(page.locator('tbody tr').first()).toBeVisible() // the test shop has rows everywhere
    await followLinks(`the ${t.name} list`)

    if (!t.primary_key) continue
    await page.goto(`t/${t.name}`)
    await page.locator('tbody tr').first().locator('td').last().click()
    await expect(page).toHaveURL(new RegExp(`/t/${t.name}/r/`))
    await expect(page.locator('main form')).toBeVisible()
    await expectRealPage(page, `a ${t.name} record`)
    const record = page.url()

    for (const r of t.related) {
      await page.goto(record)
      // The tab's name, then how many rows it has.
      const exact = new RegExp('^' + r.label.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '\\s*[\\d,]*$')
      await page.locator('label.tab', { hasText: exact }).click()
      const panel = page.locator('[data-tab-panel]:visible')
      await expect(panel.getByText(/\d+ rows?|yet\./).first()).toBeVisible()
      await expectRealPage(page, `the ${r.label} tab of ${record}`)
    }
    await page.goto(record)
    await followLinks(record)
  }

  await page.goto('setup')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Setup')
  const setup = await (await page.request.get('api/setup')).json()
  // The facts, how types are read, the YAML, every table, hidden ones too,
  // and the procedures and triggers (each view's folded SQL aside).
  await expect(page.locator('main details').filter({ hasNotText: 'Show the SQL' })).toHaveCount(4 + setup.tables.length)
  await expectRealPage(page, 'the Setup page')

  for (const v of schema.views) {
    await page.goto(`v/${v.name}`)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(v.label)
    await expectRealPage(page, v.name)
    await page.locator('tbody tr').first().locator('td').first().click()
    // A row opens its record; in a grouped view, a group opens its rows.
    await expect(page).toHaveURL(new RegExp(v.group_by ? `/t/${v.table}\\?f=` : `/t/${v.table}/r/`))
    await expectRealPage(page, `a row of the ${v.name} view`)
  }

  expect(errors).toEqual([])
})
