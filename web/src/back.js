import { table, view, recordTitles } from './state.js'

// Going back the way a page was opened. A link carries the trail of pages
// behind it, most recent first, one ?from= each (a filtered list, a view, a
// parent's tab, a search on Home): the back link, and a delete, return to the
// first, which gets the rest of the trail, after a reload or in a new tab too.
// Each step adds only its own address, so the address grows by one short
// piece per step.

// trail is the pages a page was opened from, most recent first; only paths
// inside the admin, never another site.
export function trail(query) {
  const raw = query?.from
  return (Array.isArray(raw) ? raw : raw ? [raw] : []).filter(safe)
}

const safe = (v) => typeof v === 'string' && /^\/(?![/\\])/.test(v)

// split parts a router address into the page itself and the trail behind it.
function split(fullPath) {
  const at = fullPath.indexOf('?')
  if (at < 0) return { page: fullPath, behind: [] }
  const keep = []
  const behind = []
  for (const part of fullPath.slice(at + 1).split('&')) {
    if (!part) continue
    if (part.startsWith('from=')) behind.push(decode(part.slice(5)))
    else keep.push(part)
  }
  return { page: fullPath.slice(0, at) + (keep.length ? '?' + keep.join('&') : ''), behind: behind.filter(safe) }
}

function decode(s) {
  try {
    return decodeURIComponent(s.replace(/\+/g, ' '))
  } catch {
    return ''
  }
}

// withTrail puts a trail on a link.
export function withTrail(path, pages) {
  if (!pages.length) return path
  return path + (path.includes('?') ? '&' : '?') + pages.map((p) => 'from=' + encodeURIComponent(p)).join('&')
}

// withFrom is a link followed from the page at fullPath: that page leads the
// trail, and the pages behind it follow.
// A link to a page already in the trail goes back to it rather than round
// again: the trail is cut to what was behind that page, so Back never leads
// to the page you're on (a customer, its order, the order's customer).
export function withFrom(path, fullPath) {
  if (!fullPath) return path
  const { page, behind } = split(fullPath)
  const pages = [page, ...behind]
  const target = path.split('?')[0]
  const seen = pages.findIndex((p) => p.split('?')[0] === target)
  return withTrail(path, seen < 0 ? pages : pages.slice(seen + 1))
}

// keepTrail moves a page's trail to another address (a new record's own
// address once it is saved).
export const keepTrail = (path, query) => withTrail(path, trail(query))

// backTo is where a back link leads and what it says: the first page of the
// trail, by name, carrying the rest; with no trail, the table's list.
export function backTo(pages, tableName) {
  if (!pages.length) return { to: `/t/${tableName}`, label: `Back to ${table(tableName)?.label || tableName}` }
  const [first, ...rest] = pages
  const to = withTrail(first, rest)
  const path = first.split('?')[0]
  let m
  if (/^\/t\/[^/]+\/r\/[^/]+$/.test(path)) {
    const name = recordTitles[path]
    return { to, label: name ? `Back to ${name}` : 'Back' }
  }
  if ((m = path.match(/^\/t\/([^/]+)$/))) return { to, label: `Back to ${table(decodeURIComponent(m[1]))?.label || m[1]}` }
  if ((m = path.match(/^\/v\/([^/]+)$/))) return { to, label: `Back to ${view(decodeURIComponent(m[1]))?.label || m[1]}` }
  if (path === '/') return { to, label: 'Back to Home' }
  return { to, label: 'Back' }
}
