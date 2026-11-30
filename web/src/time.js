// Dates and times, shown the same way everywhere: "20 Nov 2026, 18:30".
// Datetimes come from the server in UTC (a column without a time zone is
// taken as UTC, as Rails, Laravel and Django store them) and are shown in
// the viewer's own time, with a recent one as "3 hours ago"; the exact UTC
// time and the viewer's zone are one hover away.

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
const pad = (n) => String(n).padStart(2, '0')

// parseUTC reads "2026-11-20 18:30:16" as UTC.
export function parseUTC(s) {
  const m = /^(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2})(?::(\d{2}))?/.exec(String(s))
  return m ? new Date(Date.UTC(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], +(m[6] || 0))) : null
}

// formatDate: "2026-11-20" -> "20 Nov 2026" (a date has no time zone).
export function formatDate(s) {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(String(s))
  return m ? `${+m[3]} ${MONTHS[+m[2] - 1]} ${m[1]}` : String(s)
}

// formatTime: "18:30:16" -> "18:30" (seconds only when they aren't zero).
export function formatTime(s) {
  const m = /^(\d{2}):(\d{2})(?::(\d{2}))?/.exec(String(s))
  return m ? `${m[1]}:${m[2]}${m[3] && m[3] !== '00' ? ':' + m[3] : ''}` : String(s)
}

// formatDateTime shows a UTC datetime in a time zone (the viewer's by default).
export function formatDateTime(s, timeZone) {
  const d = parseUTC(s)
  if (!d) return String(s)
  const p = Object.fromEntries(
    new Intl.DateTimeFormat('en-GB', { timeZone, year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
      .formatToParts(d)
      .map((x) => [x.type, x.value]),
  )
  return `${p.day} ${p.month} ${p.year}, ${p.hour}:${p.minute}`
}

// relativeTime: "just now", "5 minutes ago", "in 3 days"; null past 30 days,
// where the date says more.
export function relativeTime(s, now = Date.now()) {
  const d = parseUTC(s)
  if (!d) return null
  const secs = Math.round((d.getTime() - now) / 1000)
  const abs = Math.abs(secs)
  if (abs < 45) return 'just now'
  const steps = [
    [3600, 60, 'minute'],
    [86400, 3600, 'hour'],
    [86400 * 30, 86400, 'day'],
  ]
  for (const [limit, unit, name] of steps) {
    if (abs < limit) {
      const n = Math.max(1, Math.round(abs / unit))
      const words = `${n} ${name}${n === 1 ? '' : 's'}`
      return secs < 0 ? `${words} ago` : `in ${words}`
    }
  }
  return null
}

// exactTime is the hover text: the stored UTC time to the second, and the
// viewer's own time with its zone.
export function exactTime(s) {
  const d = parseUTC(s)
  if (!d) return String(s)
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
  const utc = `${formatDateTime(s, 'UTC')}:${pad(d.getUTCSeconds())} UTC`
  return zone === 'UTC' || zone === 'Etc/UTC' ? utc : `${utc} · ${formatDateTime(s)} ${zone.replace(/_/g, ' ')}`
}
