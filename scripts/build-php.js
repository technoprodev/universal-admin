#!/usr/bin/env node
/**
 * Merges api/db/db.php + api/core.php + api/api.php into a single
 * self-contained dist/api.php. The result is one file that only needs
 * config.php alongside it to run.
 */

const fs = require('fs')
const path = require('path')

const root = path.join(__dirname, '..')
const dist = path.join(root, 'dist')

fs.mkdirSync(dist, { recursive: true })

const sources = [
  path.join(root, 'api/db/db.php'),
  path.join(root, 'api/core.php'),
  path.join(root, 'api/api.php'),
]

let output = ''

for (let i = 0; i < sources.length; i++) {
  let content = fs.readFileSync(sources[i], 'utf8')

  if (i > 0) {
    // Strip the opening <?php tag from subsequent files
    content = content.replace(/^<\?php\r?\n/, '')
  }

  // Strip internal requires that are no longer needed in the merged file
  content = content.replace(/^require __DIR__ \. '\/db\/db\.php';\r?\n/m, '')
  content = content.replace(/^require __DIR__ \. '\/core\.php';\r?\n/m, '')

  output += content
}

const outFile = path.join(dist, 'api.php')
fs.writeFileSync(outFile, output)
console.log('Merged PHP source into dist/api.php')
