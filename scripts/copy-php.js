#!/usr/bin/env node
/**
 * Copies PHP source files from api/ into dist/ for development.
 * Preserves the require paths that api.php expects at runtime.
 *
 * dist/api.php   requires __DIR__ . '/core.php'
 * dist/api.php   requires __DIR__ . '/db/db.php'
 * dist/api.php   requires __DIR__ . '/config.php'  ← user-managed, not touched
 */

const fs = require('fs')
const path = require('path')

const root = path.join(__dirname, '..')
const dist = path.join(root, 'dist')

fs.mkdirSync(path.join(dist, 'db'), { recursive: true })

const copies = [
  ['api/api.php',   'dist/api.php'],
  ['api/core.php',  'dist/core.php'],
  ['api/db/db.php', 'dist/db/db.php'],
]

for (const [src, dst] of copies) {
  fs.copyFileSync(path.join(root, src), path.join(root, dst))
}

console.log('PHP source files copied to dist/ for development.')
