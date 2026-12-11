import { test, expect } from 'vitest'
import { ranks, layout, sides, path, around, mostLinked } from './diagram.js'

const col = (name, table) => ({ name, relation: table ? { table, key: 'id', display: 'name' } : null })
const shop = [
  { name: 'orders', columns: [col('id'), col('customer_id', 'customers'), col('outlet_id', 'outlets')] },
  { name: 'customers', columns: [col('id'), col('outlet_id', 'outlets'), col('referred_by', 'customers')] },
  { name: 'outlets', columns: [col('id'), col('name')] },
  { name: 'order_items', columns: [col('id'), col('order_id', 'orders')] },
]

test('around a table: the tables it links with, either way, and further with more steps', () => {
  expect([...around(shop, 'customers')].sort()).toEqual(['customers', 'orders', 'outlets'])
  expect([...around(shop, 'customers', 2)].sort()).toEqual(['customers', 'order_items', 'orders', 'outlets'])
  expect(mostLinked(shop)).toBe('orders')
})

test('a table stands right of every table it points to', () => {
  const r = ranks(shop)
  expect(Object.fromEntries(r)).toEqual({ outlets: 0, customers: 1, orders: 2, order_items: 3 })
})

test('a table only one other table points to stands just before it', () => {
  const tables = [...shop, { name: 'products', columns: [col('id')] }]
  tables[3] = { name: 'order_items', columns: [col('id'), col('order_id', 'orders'), col('product_id', 'products')] }
  expect(ranks(tables).get('products')).toBe(2)
})

test('a loop of links is cut, not followed forever', () => {
  const loop = [
    { name: 'a', columns: [col('b_id', 'b')] },
    { name: 'b', columns: [col('a_id', 'a')] },
  ]
  const r = ranks(loop)
  expect([...r.values()].sort()).toEqual([0, 1])
})

test('boxes go in columns by rank, without overlapping', () => {
  const sizes = Object.fromEntries(shop.map((t) => [t.name, { w: 100, h: 50 }]))
  const { boxes, width, height } = layout(shop, sizes, { gapX: 20, gapY: 10, pad: 0 })
  expect(boxes.outlets.x).toBe(0)
  expect(boxes.customers.x).toBe(120)
  expect(boxes.order_items.x).toBe(360)
  expect(width).toBe(460)
  expect(height).toBe(50)
})

test('a line leaves from the side facing the other box', () => {
  const left = { x: 0, w: 100 }
  const right = { x: 200, w: 100 }
  expect(sides(right, left)).toEqual([{ x: 200, dir: -1 }, { x: 100, dir: 1 }])
  expect(sides(left, { x: 0, w: 100 })).toEqual([{ x: 100, dir: 1 }, { x: 100, dir: 1 }])
  expect(path({ x: 200, y: 10, dir: -1 }, { x: 100, y: 30, dir: 1 })).toBe('M200 10 C150 10, 150 30, 100 30')
})
