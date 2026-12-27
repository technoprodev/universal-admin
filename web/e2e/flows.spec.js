import { test, expect } from '@playwright/test'
import { watch, login } from './helpers.js'

// The everyday tasks, on the test shop (see internal/testdb): customers ana
// (Downtown, has orders), budi (Airport) and cici (no outlet). Tests run in
// order and share the database, so each leaves it as the next expects.

const toast = (page) => page.locator('#toast')

test('search and filters narrow the list, and live in the URL', async ({ page }) => {
  const errors = watch(page)
  await login(page)
  await page.goto('t/customers')
  await page.getByRole('searchbox', { name: 'Search Customers' }).fill('budi')
  await expect(page.locator('tbody tr')).toHaveCount(1)
  await expect(page).toHaveURL(/q=budi/)
  await page.getByRole('searchbox', { name: 'Search Customers' }).fill('')
  await expect(page.locator('tbody tr')).toHaveCount(3)

  await page.getByRole('button', { name: 'Filters' }).click()
  const outlet = page.locator('#f-outlet_id')
  await outlet.click()
  await outlet.fill('air')
  await outlet.press('Enter')
  await outlet.fill('none')
  await outlet.press('Enter')
  await page.getByRole('button', { name: 'Apply' }).click()
  await expect(page.locator('tbody tr')).toHaveCount(2) // budi (Airport) and cici (no outlet)
  await expect(page.getByText('Outlet: Airport, None')).toBeVisible()

  await page.reload()
  await expect(page.locator('tbody tr')).toHaveCount(2)
  await page.getByRole('button', { name: 'Remove filter: Outlet: Airport, None' }).click()
  await expect(page.locator('tbody tr')).toHaveCount(3)
  expect(errors).toEqual([])
})

test('the filter panel counts the rows behind each choice', async ({ page }) => {
  const errors = watch(page, ['/counts'])
  await login(page)
  await page.goto('t/customers')
  await page.getByRole('button', { name: 'Filters' }).click()
  const status = page.locator('label', { hasText: 'Active' })
  await expect(status).toContainText('2')
  await expect(page.locator('label', { hasText: 'Banned' })).toContainText('1')
  await page.locator('#f-outlet_id').click()
  await expect(page.getByRole('option', { name: /Airport/ })).toContainText('1')
  expect(errors).toEqual([])
})

test('a grouped view totals each group, and a group opens its rows', async ({ page }) => {
  const errors = watch(page)
  await login(page)
  await page.getByRole('link', { name: 'Sales by city' }).filter({ visible: true }).first().click()
  await expect(page.locator('thead th')).toContainText(['Outlet city', 'Orders', 'Sum of total'])
  const jakarta = page.locator('tbody tr', { hasText: 'Jakarta' })
  await expect(jakarta).toContainText('2')
  await jakarta.click()
  await expect(page).toHaveURL(/\/t\/orders\?f=/)
  await expect(page.locator('tbody tr')).toHaveCount(2)
  await expect(page.getByText('Outlet city: Jakarta')).toBeVisible()
  expect(errors).toEqual([])
})

test('the sort menu orders the list and says how in words', async ({ page }) => {
  const errors = watch(page)
  await login(page)
  await page.goto('t/customers')
  await expect(page.getByRole('button', { name: /^Sort: ID, high to low/ })).toBeVisible()
  await page.getByRole('button', { name: /^Sort:/ }).click()
  await page.getByRole('button', { name: 'Email, A to Z' }).click()
  await expect(page).toHaveURL(/s=email/)
  await expect(page.locator('tbody tr').first()).toContainText('ana@x.com')
  await expect(page.getByRole('button', { name: /^Sort: Email, A to Z/ })).toBeVisible()
  expect(errors).toEqual([])
})

test('the Setup page reads the config and offers it as YAML', async ({ page }) => {
  const errors = watch(page)
  await login(page)
  await page.goto('setup')
  await expect(page.locator('summary', { hasText: 'Overview' })).toContainText('SQLite')
  await page.locator('summary', { hasText: 'How types are read' }).click()
  await expect(page.locator('[data-types] dl', { has: page.getByText('Read as') })).toContainText('Text')
  // Each view shows the query behind it, folded.
  await page.locator('summary', { hasText: 'Show the SQL' }).first().click()
  await expect(page.locator('pre', { hasText: 'FROM "orders" b' }).first()).toBeVisible()
  await page.locator('summary', { hasText: 'Overview' }).click()
  await expect(page.locator('[data-facts]')).toContainText('No login (SQLite has no accounts)')
  // What's off says what turns it on.
  const off = page.locator('[data-checklist] li[data-on=false]', { hasText: 'Changing data from the Query page' })
  await expect(off).toContainText('To turn it on: query: write')
  await expect(page.locator('[data-checklist]')).toContainText('Config file: web/e2e/config.yaml')
  await page.locator('summary', { hasText: 'Customers' }).click()
  // Status's choices come from e2e/config.yaml, so they read as set in the config.
  const status = page.locator('[data-setup-column]', { hasText: 'status' }).filter({ hasText: 'Choices' })
  await expect(status.locator('dd', { hasText: 'Active, Banned' })).toHaveAttribute('title', 'Set in your config file')
  await page.locator('summary', { hasText: 'Show the YAML' }).click()
  const yaml = page.locator('details', { hasText: 'Show the YAML' }).locator('pre')
  await expect(yaml).toContainText('connect: sqlite:./.e2e/shop.db')
  await expect(yaml).not.toContainText('$2a$')
  expect(errors).toEqual([])
})

test('the Appearance panel changes the look at once and is remembered', async ({ page }) => {
  const errors = watch(page)
  await login(page)
  await page.goto('t/customers')
  const html = page.locator('html')
  await page.getByRole('button', { name: 'Appearance' }).filter({ visible: true }).click()
  const panel = page.getByRole('dialog', { name: 'Appearance' })
  await expect(panel.getByRole('radio', { name: 'Device' })).toHaveAttribute('aria-checked', 'true')
  await panel.getByRole('radio', { name: 'Midnight' }).click()
  await expect.poll(() => page.evaluate(() => document.documentElement.style.colorScheme)).toBe('dark')
  await panel.getByRole('radio', { name: 'Navy' }).click()
  await expect(html).toHaveAttribute('data-sidebar', 'navy')
  await panel.getByLabel('Rounded corners').uncheck()
  await expect(html).toHaveAttribute('data-rounded', 'off')
  await panel.getByRole('button', { name: 'Done' }).click()
  await page.reload()
  await expect(html).toHaveAttribute('data-sidebar', 'navy')
  await expect.poll(() => page.evaluate(() => document.documentElement.style.colorScheme)).toBe('dark')
  await page.getByRole('button', { name: 'Appearance' }).filter({ visible: true }).click()
  await panel.getByRole('button', { name: 'Reset' }).click()
  await expect(html).toHaveAttribute('data-sidebar', 'plain')
  await expect(html).toHaveAttribute('data-rounded', 'on')
  await expect(panel.getByRole('radio', { name: 'Device' })).toHaveAttribute('aria-checked', 'true')
  expect(errors).toEqual([])
})

test('addresses that lead nowhere get a not-found page with a way back', async ({ page }) => {
  const errors = watch(page, ['/rows/999'])
  await login(page)
  for (const [path, title, back] of [
    ['nothing/here', 'Page not found', 'Go to the start'],
    ['t/planets', 'Table not found', 'Go to the start'],
    ['v/planets', 'View not found', 'Go to the start'],
    ['t/customers/r/999', 'Customer not found', 'Back to Customers'],
  ]) {
    await page.goto(path)
    await expect(page.getByRole('heading', { level: 1 }), path).toHaveText(title)
    await expect(page.getByRole('link', { name: back }), path).toBeVisible()
  }
  await page.getByRole('link', { name: 'Back to Customers' }).click()
  await expect(page).toHaveURL(/\/t\/customers$/)
  expect(errors).toEqual([])
})

test('the query page runs the statement under the cursor and keeps the script', async ({ page }) => {
  const errors = watch(page, ['/api/query'])
  await login(page)
  await page.getByRole('link', { name: 'Query' }).filter({ visible: true }).click()
  const editor = page.getByLabel('SQL')
  await editor.fill('SELECT email FROM customers ORDER BY id;\nSELECT name FROM outlets ORDER BY id;')
  await editor.evaluate((el) => {
    el.focus()
    el.selectionStart = el.selectionEnd = el.value.indexOf('outlets')
  })
  await page.keyboard.press('Control+Enter')
  await expect(page.locator('main thead th')).toHaveText(['name'])
  await expect(page.locator('main tbody tr')).toHaveCount(3)
  await expect(page.getByText(/^3 rows · \d+ ms$/)).toBeVisible()

  await page.waitForTimeout(400) // the script saves a moment after typing
  await page.reload()
  await expect(page.getByLabel('SQL')).toHaveValue(/SELECT name FROM outlets/)

  await page.getByLabel('SQL').fill('DELETE FROM orders')
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText(/can only read/)).toBeVisible()
  await expect(page.locator('label.tab', { hasText: 'History' })).toContainText(/History\s*\d/) // the run is in the history
  expect(errors).toEqual([])
})

test('query tabs keep their own scripts; close, clear and Undo', async ({ page }) => {
  const errors = watch(page)
  await login(page)
  await page.getByRole('link', { name: 'Query' }).filter({ visible: true }).click()
  const editor = page.getByLabel('SQL')
  const tabs = page.getByRole('radiogroup', { name: 'Query tabs' })
  await editor.fill('SELECT 1 AS one;')

  await page.getByRole('button', { name: 'New tab' }).click()
  await expect(editor).toHaveValue('')
  await editor.fill('SELECT 2 AS two;')
  await page.keyboard.press('Control+Enter')
  await expect(page.locator('main thead th')).toHaveText(['two'])

  // Each tab its own script and result.
  await tabs.locator('label').first().click()
  await expect(editor).toHaveValue('SELECT 1 AS one;')
  await expect(page.locator('main thead th')).toHaveCount(0)

  // Renamed, and kept over a reload.
  await tabs.locator('label').nth(1).dblclick()
  await page.getByLabel('Tab name').fill('Twos')
  await page.getByLabel('Tab name').press('Enter')
  await page.waitForTimeout(400)
  await page.reload()
  await expect(tabs.locator('label')).toHaveText([/Query 1/, /Twos/])

  // Closed, then back with Undo.
  await page.getByRole('button', { name: 'Close Twos' }).click()
  await expect(tabs.locator('label')).toHaveCount(1)
  await page.locator('#toast').getByRole('button', { name: 'Undo' }).click()
  await expect(tabs.locator('label')).toHaveCount(2)
  await expect(editor).toHaveValue('SELECT 2 AS two;')

  // Clear empties the open tab, Undo puts it back.
  await page.getByRole('button', { name: 'Clear', exact: true }).click()
  await expect(editor).toHaveValue('')
  await page.locator('#toast').getByRole('button', { name: 'Undo' }).click()
  await expect(editor).toHaveValue('SELECT 2 AS two;')

  // Close all leaves one empty tab.
  await page.getByRole('button', { name: 'More tab actions' }).click()
  await page.getByRole('button', { name: 'Close all tabs' }).click()
  await expect(tabs.locator('label')).toHaveCount(1)
  await expect(editor).toHaveValue('')
  expect(errors).toEqual([])
})

test('create, change and delete a customer', async ({ page }) => {
  const errors = watch(page, ['/rows'])
  await login(page)
  await page.goto('t/customers')
  await page.getByRole('link', { name: 'New' }).click()
  await page.getByRole('button', { name: 'Create' }).click()
  await expect(page.getByText('is required')).toBeVisible() // email left empty

  await page.locator('#in-email').fill('dodi@x.com')
  const outlet = page.locator('#in-outlet_id')
  await outlet.click()
  await outlet.fill('harb')
  await outlet.press('Enter')
  await page.getByRole('button', { name: 'Create' }).click()
  await expect(toast(page)).toContainText('created')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('dodi@x.com')
  await expect(page.locator('#in-outlet_id')).toHaveValue('Harbor')

  await page.locator('#in-notes').fill('met at the market')
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(toast(page)).toContainText('Saved')
  await page.reload()
  await expect(page.locator('#in-notes')).toHaveValue('met at the market')

  await page.getByRole('button', { name: 'Delete' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click()
  await expect(toast(page)).toContainText('deleted')
  await expect(page).toHaveURL(/\/t\/customers$/)
  await expect(page.getByText('dodi@x.com')).toHaveCount(0)
  // Only the 400 of the empty form is allowed among /rows requests.
  expect(errors).toEqual([])
})

test('a refused delete explains why', async ({ page }) => {
  const errors = watch(page, ['/rows/1'])
  await login(page)
  await page.goto('t/customers/r/1')
  await page.getByRole('button', { name: 'Delete' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click()
  await expect(toast(page)).toContainText('Other rows still point to this one')
  await expect(page).toHaveURL(/\/t\/customers\/r\/1/)
  expect(errors).toEqual([])
})

test('a cell changes in place: double-click, Enter saves, Esc puts back', async ({ page }) => {
  const errors = watch(page, ['/rows/2'])
  await login(page)
  await page.goto('t/customers')
  const cell = page.locator('tbody tr', { hasText: 'budi' }).locator('td[data-editable]', { hasText: 'budi' })
  const before = (await cell.innerText()).trim()
  const box = page.locator('[data-cell-editor] input')

  await cell.dblclick()
  await expect(box).toBeFocused()
  await expect(page).toHaveURL(/\/t\/customers$/) // the double-click didn't open the row
  await box.press('End')
  await box.pressSequentially('.id')
  await box.press('Enter')
  await expect(cell).toHaveText(before + '.id')
  await page.reload()
  await expect(cell).toHaveText(before + '.id')

  await cell.dblclick()
  await box.pressSequentially('zzz')
  await box.press('Escape')
  await expect(cell).toHaveText(before + '.id')

  // A refusal stays in the cell, with the reason, until fixed or Esc.
  await cell.dblclick()
  await box.fill('')
  await box.press('Enter')
  await expect(page.locator('[data-cell-editor]')).toContainText('is required')
  await box.fill(before)
  await box.press('Enter')
  await expect(cell).toHaveText(before)

  // A link in a cell (the outlet): a double-click changes the cell rather
  // than following the link. The first Esc closes the suggestions.
  const outlet = page.locator('tbody tr', { hasText: 'budi' }).locator('td[data-editable] a').first()
  await outlet.dblclick()
  await expect(page.locator('[data-cell-editor]')).toHaveCount(1)
  await expect(page).toHaveURL(/\/t\/customers$/)
  await page.keyboard.press('Escape')
  await page.keyboard.press('Escape')
  await expect(page.locator('[data-cell-editor]')).toHaveCount(0)

  // A single click still opens the row.
  await cell.click()
  await expect(page).toHaveURL(/\/t\/customers\/r\/2\?from=%2Ft%2Fcustomers$/)
  expect(errors).toEqual([]) // only the 400 of the emptied email
})

test('the Columns menu picks what the list shows, remembered in this browser', async ({ page }) => {
  const errors = watch(page)
  await login(page)
  await page.goto('t/customers')
  await expect(page.locator('tbody tr').first()).toBeVisible() // not the loading placeholder's headers
  const headers = page.locator('thead th')
  const before = await headers.count()
  await page.getByRole('button', { name: 'Columns' }).click()
  const menu = page.locator('#columns-menu')
  const last = menu.locator('label', { has: page.locator('input:checked') }).last()
  const name = (await last.innerText()).trim()
  await last.locator('input').uncheck()
  await expect(headers).toHaveCount(before - 1)
  await expect(page.locator('thead th', { hasText: name })).toHaveCount(0)

  await page.reload()
  await expect(headers).toHaveCount(before - 1)

  await page.getByRole('button', { name: 'Columns' }).click()
  await menu.getByRole('button', { name: 'Show all' }).click()
  await expect(headers).toHaveCount((await menu.locator('input').count()) + 1) // and the select-all box
  await menu.getByRole('button', { name: 'Reset' }).click()
  await expect(headers).toHaveCount(before)
  expect(errors).toEqual([])
})

test('change many rows at once', async ({ page }) => {
  const errors = watch(page)
  await login(page)
  await page.goto('t/customers')
  await page.getByLabel('Select row 2').check({ force: true })
  await page.getByLabel('Select row 3').check({ force: true })
  await expect(page.getByText('2 selected')).toBeVisible()
  await page.getByRole('button', { name: 'Change' }).click()
  await page.getByRole('dialog').locator('#bulk-value').selectOption({ label: 'Banned' })
  await page.getByRole('dialog').getByRole('button', { name: 'Change' }).click()
  await expect(toast(page)).toContainText('Changed 2 rows')
  await expect(page.locator('tbody tr', { hasText: 'Banned' })).toHaveCount(2)
  expect(errors).toEqual([])
})

test('"Add" in a tab of linked rows starts a new row pointing back', async ({ page }) => {
  const errors = watch(page)
  await login(page)
  await page.goto('t/customers/r/2')
  await page.locator('label.tab', { hasText: 'Orders (Customer)' }).click()
  await page.locator('[data-tab-panel]:visible').getByRole('link', { name: 'Add' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('New Order')
  await expect(page.locator('#in-customer_id')).toHaveValue('budi@x.com')
  await page.locator('#in-total').fill('12.50')
  await page.getByRole('button', { name: 'Create' }).click()
  await expect(toast(page)).toContainText('created')
  await expect(page.locator('#in-total')).toHaveValue(/^12\.50?$/)
  expect(errors).toEqual([])
})

test('a row opened from a tab goes back to that tab', async ({ page }) => {
  const errors = watch(page)
  await login(page)
  await page.goto('t/customers/r/2')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('budi@x.com')
  await page.locator('label.tab', { hasText: 'Orders (Customer)' }).click()
  await expect(page).toHaveURL(/tab=orders\.customer_id/)
  await page.locator('[data-tab-panel]:visible tbody tr').first().locator('td').nth(1).click()
  await expect(page).toHaveURL(/\/t\/orders\/r\/.*from=/)
  const back = page.getByRole('link', { name: 'Back to budi@x.com' })
  await expect(back).toBeVisible()
  await back.click()
  await expect(page).toHaveURL(/\/t\/customers\/r\/2\?tab=orders\.customer_id/)
  await expect(page.locator('label.tab:has(input:checked)')).toContainText('Orders (Customer)')
  expect(errors).toEqual([])
})

test('a row opened from a searched list goes back to the list as it was', async ({ page }) => {
  const errors = watch(page)
  await login(page)
  await page.goto('t/customers?q=budi')
  await expect(page.locator('tbody tr')).toHaveCount(1)
  await page.locator('tbody tr').first().locator('td').nth(1).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('budi@x.com')
  await page.getByRole('link', { name: 'Back to Customers' }).click()
  await expect(page).toHaveURL(/\/t\/customers\?q=budi$/)
  await expect(page.getByRole('searchbox', { name: 'Search Customers' })).toHaveValue('budi')
  await expect(page.locator('tbody tr')).toHaveCount(1)
  expect(errors).toEqual([])
})

test('a Home search result goes back to Home with the search kept', async ({ page }) => {
  const errors = watch(page)
  await login(page)
  await page.goto('')
  await page.getByLabel('Search every table').fill('budi')
  await expect(page).toHaveURL(/\?q=budi$/)
  await page.locator('section[aria-live] a[href*="/r/"]').first().click()
  await page.getByRole('link', { name: 'Back to Home' }).click()
  await expect(page.getByLabel('Search every table')).toHaveValue('budi')
  await expect(page.locator('section[aria-live] a[href*="/r/"]').first()).toBeVisible()
  expect(errors).toEqual([])
})

test('Reset puts unsaved changes back, and Undo brings them again', async ({ page }) => {
  const errors = watch(page)
  await login(page)
  await page.goto('t/customers/r/2')
  const email = page.locator('#in-email')
  const before = await email.inputValue()
  await expect(page.getByRole('button', { name: 'Reset' })).toHaveCount(0)
  await email.fill('changed@example.com')
  await page.getByRole('button', { name: 'Reset' }).click()
  await expect(email).toHaveValue(before)
  await expect(page.getByText('No changes')).toBeVisible()
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(email).toHaveValue('changed@example.com')
  await expect(page.getByText('1 unsaved change')).toBeVisible()
  expect(errors).toEqual([])
})
