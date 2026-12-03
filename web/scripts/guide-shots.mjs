// Takes the guide pages' pictures (site/images/guides) from the samples on
// the try page, so they show what the admin really makes of each
// framework's database:
//
//   scripts/try-build.sh                         (assembles site/try)
//   python3 -m http.server -d site 8000          (in another terminal)
//   cd web && node scripts/guide-shots.mjs
//
// The site's address can be set with UA_SITE (default http://localhost:8000/).
import { chromium } from '@playwright/test'
import { mkdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const site = process.env.UA_SITE || 'http://localhost:8000/'
const dir = fileURLToPath(new URL('../../site/images/guides/', import.meta.url))
mkdirSync(dir, { recursive: true })

// Each guide's picture: its sample, and the page that makes its point.
const shots = {
  rails: ['rails', 't/stores/r/1'], // user_id without a foreign key, shown by name; the store's products in a tab
  laravel: ['laravel', 't/users/r/1'], // a user with their comments and posts; password and token hidden
  django: ['django', 't/polls_choice'], // each choice shows its question's text
}

const browser = await chromium.launch()
for (const [name, [sample, path]] of Object.entries(shots)) {
  // The bar above the admin is about 45px: 845 leaves the admin 1280 x 800.
  const page = await browser.newPage({ viewport: { width: 1280, height: 845 }, deviceScaleFactor: 2 })
  await page.goto(new URL(`try/?sample=${sample}`, site).href)
  await page.waitForSelector('#app:not([hidden])', { timeout: 60000 })
  const frame = () => page.frames().find((f) => f.url().includes('/try/app/'))
  await page.waitForFunction(() => document.querySelector('#app').contentDocument?.querySelector('main'), null, { timeout: 30000 })
  await frame().goto(new URL(`try/app/${path}`, site).href)
  await frame().waitForSelector('main h1, main table', { timeout: 30000 })
  await page.waitForTimeout(800)
  await page.locator('#app').screenshot({ path: dir + name + '.png' })
  console.log('saved', name)
  await page.close()
}
await browser.close()
