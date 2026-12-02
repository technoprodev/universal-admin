// Retakes the landing page's screenshots (site/images) from the tour, so
// they show the app as it is now:
//
//   scripts/tour.sh 5                      (in one terminal: the tour, every setting)
//   cd web && node scripts/site-shots.mjs  (in another)
//
// Optional: the tour's address as the first argument (default
// http://127.0.0.1:8080/).
import { chromium } from '@playwright/test'
import { fileURLToPath } from 'node:url'

const base = process.argv[2] || 'http://127.0.0.1:8080/'
const out = (name) => fileURLToPath(new URL(`../../site/images/${name}`, import.meta.url))
const size = { width: 1280, height: 760 }

const browser = await chromium.launch()

async function open(theme = 'light') {
  const ctx = await browser.newContext({ viewport: size, colorScheme: theme === 'dark' ? 'dark' : 'light' })
  await ctx.addInitScript((t) => localStorage.setItem('ua-theme', t), theme)
  const page = await ctx.newPage()
  await page.goto(base)
  await page.waitForURL(/login/)
  await page.waitForLoadState('networkidle')
  await page.fill('#login-user', 'tour_owner')
  await page.fill('#login-pass', 'tour-owner')
  await page.click('button[type=submit]')
  await page.waitForSelector('nav[aria-label=Databases] a')
  await page.locator('nav[aria-label=Databases] a').first().click()
  await page.waitForURL(/\/tour\//)
  return { page, root: page.url(), close: () => ctx.close() }
}

async function settle(page) {
  await page.waitForLoadState('networkidle')
  await page.mouse.move(0, size.height - 1) // no hover highlight
  await page.waitForTimeout(500)
}

// The list, light and dark.
for (const [theme, file] of [['light', 'list.png'], ['dark', 'list-dark.png']]) {
  const { page, root, close } = await open(theme)
  await page.goto(root + 't/tasks')
  await page.waitForSelector('main tbody tr')
  await settle(page)
  await page.screenshot({ path: out(file) })
  await close()
}

// A record, scrolled so its tabs of linked rows show below the form.
{
  const { page, root, close } = await open()
  await page.goto(root + 't/projects/r/10')
  await page.waitForSelector('section tbody tr')
  await page.evaluate(() => {
    const tabs = document.querySelector('section .tabs')
    window.scrollTo(0, tabs.getBoundingClientRect().top + window.scrollY - 500)
  })
  await settle(page)
  await page.screenshot({ path: out('record.png') })
  await close()
}

// The filter panel, with a choice made.
{
  const { page, root, close } = await open()
  await page.goto(root + 't/tasks')
  await page.waitForSelector('main tbody tr')
  await page.getByRole('button', { name: 'Filters' }).click()
  await page.waitForSelector('dialog[open]')
  await page.locator('dialog[open] label', { hasText: 'doing' }).first().click()
  await page.locator('dialog[open] [data-panel-body]').evaluate((e) => (e.scrollTop = 0))
  await settle(page)
  await page.screenshot({ path: out('filters.png') })
  await close()
}

// The Setup page.
{
  const { page, root, close } = await open()
  await page.goto(root + 'setup')
  await page.waitForSelector('main h1')
  await settle(page)
  await page.screenshot({ path: out('setup.png') })
  await close()
}

await browser.close()
console.log('Saved list, list-dark, record, filters and setup in site/images.')
