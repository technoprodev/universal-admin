import { table, view, recordTitles } from './state.js'

// Going back to where a record was opened from. A link to a record carries
// the page it was opened on (?from=: a filtered list, a view, a parent's
// tab, a search on Home), so the record's back link, and a delete there,
// return to that page as it was, after a reload or in a new tab too.

// withFrom adds the page a link is followed from to the link.
export function withFrom(path, from) {
  if (!from) return path
  return path + (path.includes('?') ? '&' : '?') + 'from=' + encodeURIComponent(from)
}

// safeFrom is a from= value that may be followed: a path inside the admin,
// never another site.
export function safeFrom(value) {
  return typeof value === 'string' && /^\/(?![/\\])/.test(value) ? value : ''
}

// backTo is where a record's back link leads and what it says: the page
// it came from, by name, or else its table's list.
export function backTo(from, tableName) {
  if (!from) return { to: `/t/${tableName}`, label: `Back to ${table(tableName)?.label || tableName}` }
  const path = from.split('?')[0]
  let m
  if (/^\/t\/[^/]+\/r\/[^/]+$/.test(path)) {
    const name = recordTitles[path]
    return { to: from, label: name ? `Back to ${name}` : 'Back' }
  }
  if ((m = path.match(/^\/t\/([^/]+)$/))) return { to: from, label: `Back to ${table(decodeURIComponent(m[1]))?.label || m[1]}` }
  if ((m = path.match(/^\/v\/([^/]+)$/))) return { to: from, label: `Back to ${view(decodeURIComponent(m[1]))?.label || m[1]}` }
  if (path === '/') return { to: from, label: 'Back to Home' }
  return { to: from, label: 'Back' }
}
