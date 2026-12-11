// The diagram of tables and their links: where each table's box goes, and
// the line for each link. Tables that others point to stand to the left,
// the tables pointing at them to their right, so most lines run one way.

// refsOf lists the other tables a table's columns point to.
export function refsOf(table, names) {
  const out = new Set()
  for (const c of table.columns) if (c.relation && c.relation.table !== table.name && names.has(c.relation.table)) out.add(c.relation.table)
  return [...out]
}

// neighbours maps each table to the tables it links with, either way.
export function neighbours(tables) {
  const names = new Set(tables.map((t) => t.name))
  const out = new Map(tables.map((t) => [t.name, new Set()]))
  for (const t of tables) {
    for (const r of refsOf(t, names)) {
      out.get(t.name).add(r)
      out.get(r).add(t.name)
    }
  }
  return out
}

// around is a table and the tables within depth links of it, either way.
export function around(tables, focus, depth = 1) {
  const next = neighbours(tables)
  const seen = new Set([focus])
  let edge = [focus]
  for (let i = 0; i < depth; i++) {
    const further = []
    for (const n of edge) for (const m of next.get(n) || []) if (!seen.has(m)) seen.add(m) && further.push(m)
    edge = further
  }
  return seen
}

// mostLinked is the table with the most links, a good first focus.
export function mostLinked(tables) {
  let best = tables[0]?.name || ''
  let most = -1
  for (const [name, set] of neighbours(tables)) if (set.size > most) [best, most] = [name, set.size]
  return best
}

// ranks gives each table its column in the diagram: 0 for a table that
// points nowhere, otherwise one right of the furthest table it points to.
// Then a table moves right to stand just before the nearest table pointing
// to it, so its lines don't cross the whole diagram. A loop of links (a
// points to b, b to a) is cut where it closes.
export function ranks(tables) {
  const names = new Set(tables.map((t) => t.name))
  const byName = new Map(tables.map((t) => [t.name, t]))
  const rank = new Map()
  const visiting = new Set()
  const visit = (name) => {
    if (rank.has(name)) return rank.get(name)
    if (visiting.has(name)) return -1
    visiting.add(name)
    let r = 0
    for (const ref of refsOf(byName.get(name), names)) r = Math.max(r, visit(ref) + 1)
    visiting.delete(name)
    rank.set(name, r)
    return r
  }
  for (const t of tables) visit(t.name)
  const pointedBy = new Map(tables.map((t) => [t.name, []]))
  for (const t of tables) for (const r of refsOf(t, names)) pointedBy.get(r).push(t.name)
  for (let moved = true, rounds = 0; moved && rounds < tables.length; rounds++) {
    moved = false
    for (const t of tables) {
      const kids = pointedBy.get(t.name)
      if (!kids.length) continue
      const want = Math.min(...kids.map((k) => rank.get(k))) - 1
      if (want > rank.get(t.name)) {
        rank.set(t.name, want)
        moved = true
      }
    }
  }
  return rank
}

// layout places the boxes, given each one's size ({name: {w, h}}): one
// column per rank, each column's tables ordered near the tables they point
// to so lines cross less. Returns {boxes: {name: {x, y, w, h}}, width, height}.
export function layout(tables, sizes, { gapX = 96, gapY = 28, pad = 24 } = {}) {
  const names = new Set(tables.map((t) => t.name))
  const rank = ranks(tables)
  const columns = []
  for (const t of tables) (columns[rank.get(t.name)] ||= []).push(t)
  const incoming = new Map(tables.map((t) => [t.name, 0]))
  for (const t of tables) for (const r of refsOf(t, names)) incoming.set(r, incoming.get(r) + 1)
  const order = new Map() // a table's position within its column, for the next column's sort
  const boxes = {}
  let x = pad
  let height = 0
  for (const column of columns.filter(Boolean)) {
    const near = (t) => {
      const at = refsOf(t, names).filter((r) => order.has(r)).map((r) => order.get(r))
      return at.length ? at.reduce((a, b) => a + b, 0) / at.length : Infinity
    }
    column.sort((a, b) => near(a) - near(b) || incoming.get(b.name) - incoming.get(a.name) || a.name.localeCompare(b.name))
    let y = pad
    let w = 0
    column.forEach((t, i) => {
      const s = sizes[t.name] || { w: 200, h: 60 }
      boxes[t.name] = { x, y, w: s.w, h: s.h }
      order.set(t.name, i)
      y += s.h + gapY
      w = Math.max(w, s.w)
    })
    height = Math.max(height, y - gapY + pad)
    x += w + gapX
  }
  return { boxes, width: x - gapX + pad, height }
}

// path is the curve from one point to another, leaving and arriving
// sideways: out of the side facing the other box.
export function path(from, to) {
  const dx = Math.max(40, Math.abs(to.x - from.x) / 2)
  return `M${from.x} ${from.y} C${from.x + dx * from.dir} ${from.y}, ${to.x + dx * to.dir} ${to.y}, ${to.x} ${to.y}`
}

// sides picks where a line leaves box a and enters box b: facing sides when
// they stand apart, both right sides when they share a column.
export function sides(a, b) {
  if (b.x + b.w <= a.x) return [{ x: a.x, dir: -1 }, { x: b.x + b.w, dir: 1 }]
  if (a.x + a.w <= b.x) return [{ x: a.x + a.w, dir: 1 }, { x: b.x, dir: -1 }]
  return [{ x: a.x + a.w, dir: 1 }, { x: b.x + b.w, dir: 1 }]
}
