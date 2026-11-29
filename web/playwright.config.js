import { defineConfig } from '@playwright/test'

// Browser tests: `npm run e2e`. They build the app, start the Go server on
// a fresh test shop (e2e/serve.sh) and click through it on a desktop and a
// phone screen. The tests share one database, so they run one at a time.
export default defineConfig({
  testDir: './e2e',
  workers: 1,
  fullyParallel: false,
  reporter: [['list']],
  use: { baseURL: 'http://127.0.0.1:18090/', trace: 'retain-on-failure' },
  projects: [
    { name: 'desktop', use: { viewport: { width: 1366, height: 820 } } },
    // On a phone only the crawl runs: the flows are the same code paths.
    { name: 'phone', testMatch: /crawl/, use: { viewport: { width: 390, height: 800 }, hasTouch: true } },
  ],
  webServer: {
    command: './e2e/serve.sh',
    url: 'http://127.0.0.1:18090/api/session',
    timeout: 180_000,
    reuseExistingServer: false,
  },
})
