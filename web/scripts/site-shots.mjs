// Retakes the landing page's pictures (site/images) from the tour, so they
// show the app as it is now:
//
//   scripts/tour.sh 5                            (in one terminal: the tour, every setting)
//   cd web && node scripts/site-shots.mjs        (in another: every picture)
//   cd web && node scripts/site-shots.mjs inline (only some, by name)
//
// The tour's address can be set with UA_TOUR (default http://127.0.0.1:8080/).
// The hero is a whole page (list.png); each point under "What you get" is
// a crop of the part it talks about, at twice the pixels so it stays sharp.
import { chromium } from '@playwright/test'
import { fileURLToPath } from 'node:url'

const base = process.env.UA_TOUR || 'http://127.0.0.1:8080/'
const out = (name) => fileURLToPath(new URL(`../../site/images/${name}.png`, import.meta.url))
const desktop = { width: 1280, height: 800 }

const browser = await chromium.launch()

async function open({ theme = 'light', login = true } = {}) {
  const ctx = await browser.newContext({ viewport: desktop, deviceScaleFactor: 2, colorScheme: theme === 'light' ? 'light' : 'dark' })
  await ctx.addInitScript((t) => localStorage.setItem('ua-theme', t), theme)
  const page = await ctx.newPage()
  await page.goto(base)
  await page.waitForURL(/login/)
  await page.waitForLoadState('networkidle')
  if (login) {
    await page.fill('#login-user', 'tour_owner')
    await page.fill('#login-pass', 'tour-owner')
    await page.click('button[type=submit]')
    await page.waitForSelector('nav[aria-label=Databases] a')
    await page.locator('nav[aria-label=Databases] a').first().click()
    await page.waitForURL(/\/tour\//)
  }
  return { page, root: page.url(), close: () => ctx.close() }
}

async function settle(page) {
  await page.waitForLoadState('networkidle')
  await page.waitForTimeout(500)
}

// crop saves a 16:10 piece of the screen, width w, whose top left is at
// (x, y), kept inside the screen.
async function crop(page, name, x, y, w) {
  const h = Math.round((w * 10) / 16)
  const v = page.viewportSize()
  x = Math.max(0, Math.min(Math.round(x), v.width - w))
  y = Math.max(0, Math.min(Math.round(y), v.height - h))
  await page.screenshot({ path: out(name), clip: { x, y, width: w, height: h } })
}
const box = (page, sel) => page.locator(sel).first().boundingBox()
const column = (page, label) => page.locator('main thead th').allInnerTexts().then((ts) => ts.findIndex((t) => t.trim() === label))

const shots = {
  // The hero: the whole list page.
  async list() {
    const { page, root, close } = await open()
    await page.setViewportSize({ width: 1280, height: 760 })
    await page.goto(root + 't/tasks')
    await page.waitForSelector('main tbody tr')
    await page.mouse.move(0, 759)
    await settle(page)
    await page.screenshot({ path: out('list') })
    await close()
  },

  // Filters by name, each choice with its count.
  async filters() {
    const { page, root, close } = await open()
    await page.goto(root + 't/tasks')
    await page.waitForSelector('main tbody tr')
    await page.getByRole('button', { name: 'Filters' }).click()
    await page.waitForSelector('dialog[open]')
    await page.locator('dialog[open] label', { hasText: 'doing' }).first().click()
    await page.locator('dialog[open] label[for=f-assignee_id]').scrollIntoViewIfNeeded()
    await settle(page)
    const b = await box(page, 'dialog[open]')
    const from = await box(page, 'dialog[open] label[for=f-assignee_id]')
    await crop(page, 'filters', b.x, from.y - 16, b.width)
    await close()
  },

  // A link shows a name, and is picked by name.
  async links() {
    const { page, root, close } = await open()
    await page.goto(root + 't/projects/r/10')
    const owner = page.locator('#in-owner_id')
    await owner.waitFor()
    await owner.click()
    await owner.fill('a')
    await page.waitForSelector('[data-suggest] [role=option]')
    await settle(page)
    const b = await page.locator('[data-field]:has(#in-owner_id)').boundingBox()
    await crop(page, 'links', b.x - 16, b.y - 12, b.width + 32)
    await close()
  },

  // A record's linked rows, in tabs with counts.
  async tabs() {
    const { page, root, close } = await open()
    await page.goto(root + 't/projects/r/10')
    await page.waitForSelector('section tbody tr')
    await page.locator('section .tabs').scrollIntoViewIfNeeded()
    await page.evaluate(() => window.scrollBy(0, document.querySelector('section .tabs').getBoundingClientRect().top - 120))
    await settle(page)
    const b = await box(page, 'section .tabs')
    await crop(page, 'tabs', b.x - 24, b.y - 24, 640)
    await close()
  },

  // A cell changed in place.
  async inline() {
    const { page, root, close } = await open()
    await page.goto(root + 't/tasks')
    await page.waitForSelector('main tbody tr')
    const cell = page.locator('main tbody tr').nth(1).locator('td').nth(await column(page, 'Title'))
    await cell.dblclick()
    await page.waitForSelector('[data-cell-editor] input')
    await page.keyboard.type(' and logos')
    await settle(page)
    const b = await cell.boundingBox()
    const t = await box(page, 'main [role=region]')
    await crop(page, 'inline', t.x - 12, b.y - 110, 720)
    await page.keyboard.press('Escape')
    await close()
  },

  // Many rows selected, one change for all.
  async bulk() {
    const { page, root, close } = await open()
    await page.setViewportSize({ width: 860, height: 800 }) // narrower, so the bar and its buttons fit a readable crop
    await page.goto(root + 't/tasks')
    await page.waitForSelector('main tbody tr')
    for (const i of [1, 2, 4]) await page.locator('main tbody tr').nth(i).locator('input[type=checkbox]').check({ force: true })
    await page.mouse.move(0, 799)
    await settle(page)
    const b = await box(page, 'main [role=region]')
    const bar = await page.getByText('3 selected').boundingBox()
    await crop(page, 'bulk', b.x - 16, bar.y - 16, b.width + 32)
    await close()
  },

  // A grouped view with totals.
  async views() {
    const { page, root, close } = await open()
    await page.goto(root + 'v/hours_by_state')
    await page.waitForSelector('main tbody tr')
    await settle(page)
    const b = await box(page, 'main h1')
    await crop(page, 'views', b.x - 24, b.y - 24, 640)
    await close()
  },

  // The login page: the database's own accounts.
  async login() {
    const { page, close } = await open({ login: false })
    await page.fill('#login-user', 'tour_ana')
    await settle(page)
    const b = await box(page, 'form')
    const w = Math.round(((b.height + 48) * 16) / 10)
    await crop(page, 'login', b.x + b.width / 2 - w / 2, b.y - 24, w)
    await close()
  },

  // SQL in tabs, with a result.
  async query() {
    const { page, root, close } = await open()
    await page.goto(root + 'query')
    await page.getByLabel('SQL').fill('SELECT state, count(*) AS tasks, sum(hours) AS hours\nFROM tasks GROUP BY state ORDER BY state;')
    await page.keyboard.press('Control+Enter')
    await page.waitForSelector('main table')
    await page.getByRole('button', { name: 'New tab' }).click()
    await page.getByRole('radiogroup', { name: 'Query tabs' }).locator('label').first().click()
    await settle(page)
    const b = await box(page, '[aria-label="Query tabs"]')
    await crop(page, 'query', b.x - 24, b.y - 24, 800)
    await close()
  },

  // The dark themes.
  async dark() {
    const { page, root, close } = await open({ theme: 'midnight' })
    await page.goto(root + 't/tasks')
    await page.waitForSelector('main tbody tr')
    await page.mouse.move(0, 799)
    await settle(page)
    const b = await box(page, 'main h1')
    await crop(page, 'dark', b.x - 24, b.y - 24, 640)
    await close()
  },
}

const wanted = process.argv.slice(2).length ? process.argv.slice(2) : Object.keys(shots)
for (const name of wanted) {
  if (!shots[name]) throw new Error(`No picture called ${name}: ${Object.keys(shots).join(', ')}`)
  await shots[name]()
  console.log('saved', name)
}
await browser.close()
