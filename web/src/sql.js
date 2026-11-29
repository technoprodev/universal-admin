// Splitting a script into statements, for "run the statement the cursor is
// in". A semicolon ends a statement only outside quotes ('...', "...",
// `...`), comments (-- and /* */) and Postgres dollar quotes ($$...$$,
// $fn$...$fn$), so a ; inside a string or a function body doesn't cut it.

// statements returns [{ text, start, end }] for each non-empty statement,
// with start and end as offsets into the script (end excludes the ;).
export function statements(script) {
  const out = []
  let start = 0
  let i = 0
  const n = script.length
  const push = (end) => {
    const raw = script.slice(start, end)
    const text = raw.trim()
    if (text && !onlyComments(text)) {
      const lead = raw.length - raw.trimStart().length
      out.push({ text, start: start + lead, end: start + lead + text.length })
    }
  }
  while (i < n) {
    const c = script[i]
    const next = script[i + 1]
    if (c === '-' && next === '-') {
      const nl = script.indexOf('\n', i)
      i = nl < 0 ? n : nl + 1
    } else if (c === '/' && next === '*') {
      const close = script.indexOf('*/', i + 2)
      i = close < 0 ? n : close + 2
    } else if (c === "'" || c === '"' || c === '`') {
      i = closeQuote(script, i, c)
    } else if (c === '$') {
      const tag = /^\$[A-Za-z_]*\$/.exec(script.slice(i))
      if (tag) {
        const close = script.indexOf(tag[0], i + tag[0].length)
        i = close < 0 ? n : close + tag[0].length
      } else {
        i++
      }
    } else if (c === ';') {
      push(i)
      start = i + 1
      i++
    } else {
      i++
    }
  }
  push(n)
  return out
}

// closeQuote finds the end of a quoted run; a doubled quote ('it''s') and a
// backslash escape stay inside it.
function closeQuote(s, i, q) {
  let j = i + 1
  while (j < s.length) {
    if (s[j] === '\\') {
      j += 2
    } else if (s[j] === q) {
      if (s[j + 1] === q) j += 2
      else return j + 1
    } else {
      j++
    }
  }
  return s.length
}

function onlyComments(text) {
  return text.replace(/--[^\n]*/g, '').replace(/\/\*[\s\S]*?\*\//g, '').trim() === ''
}

// statementAt picks what to run for a cursor or selection: the selected text
// when there is one, otherwise the statement the cursor is in or right after.
export function statementAt(script, selStart, selEnd = selStart) {
  if (selEnd > selStart) {
    const picked = script.slice(selStart, selEnd).trim()
    return picked ? { text: picked.replace(/;\s*$/, ''), start: selStart, end: selEnd } : null
  }
  const list = statements(script)
  // The one the cursor is in, or ends just before (after its ;), or the last one before the cursor.
  let best = null
  for (const st of list) {
    if (selStart >= st.start && selStart <= st.end + 1) return st
    if (st.end <= selStart) best = st
  }
  return best || list[0] || null
}
