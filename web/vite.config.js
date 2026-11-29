import { writeFileSync } from 'node:fs'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// The build empties dist/, but git keeps dist/.keep so Go can compile a fresh
// clone before the first build (go:embed needs the folder). Put it back.
const keepPlaceholder = {
  name: 'keep-dist-placeholder',
  closeBundle() {
    writeFileSync(new URL('./dist/.keep', import.meta.url), 'Placeholder so go:embed compiles before the first `npm run build` in web/.\n')
  },
}

// `npm run dev` serves the app with hot reload and sends /api to the Go
// server, started separately: go run ./cmd/universal-admin --db sqlite:./app.db
export default defineConfig({
  plugins: [vue(), keepPlaceholder],
  // Relative paths, so the app works behind a proxy at any sub-path (/admin/).
  base: './',
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
  server: {
    proxy: { '/api': 'http://127.0.0.1:8080' },
  },
  // `npm test`: the app's own tests, no server (src/**/*.test.js).
  test: {
    environment: 'happy-dom',
    include: ['src/**/*.test.js'],
  },
})
