// What a column means, beyond its type, guessed from its name and value:
// a picture to preview, an address to copy, a bookkeeping flag that belongs
// with the system fields.

const IMAGE_NAME = /(^|_)(avatar|photo|picture|image|img|logo|thumbnail|icon|banner|cover)(_url|_path|_src)?$/
const IMAGE_FILE = /\.(png|jpe?g|gif|webp|svg|avif)(\?.*)?$/i

// imageURL says whether a value is a picture to preview: a web address in
// a picture-named column, or any address ending in an image file.
export function imageURL(col, value) {
  if (typeof value !== 'string' || !/^(https?:\/\/|\/)/.test(value)) return false
  return IMAGE_NAME.test(col.name) || IMAGE_FILE.test(value)
}

// bgImage is the style for Alloy's picture pattern (a .bg-img inside a
// .has-bg-img box), which fills the box the way object-fit: cover would.
// The address is quoted, so a quote or bracket in it can't end the url().
export const bgImage = (url) => ({ backgroundImage: `url(${JSON.stringify(url)})` })

export const isEmail =(col, value) => typeof value === 'string' && (col.name.includes('email') || /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value))
export const isPhone = (col, value) => typeof value === 'string' && /(^|_)(phone|mobile|whatsapp|tel|telephone)(_|$)/.test(col.name) && value !== ''

// copyable: worth a copy button.
export const copyable = (col, value) => isEmail(col, value) || isPhone(col, value)

// Flags the app's own jobs set ("profile picture processing", "synced"):
// facts about the row, not something people edit.
const INTERNAL = /(^|_)(processing|processed|synced|indexed|migrated|imported|exported)$/

// systemColumn: the row's key, its automatic timestamps, counters and
// bookkeeping flags. They go together, read-only, in the System section.
export function systemColumn(t, c) {
  // A key people type (a code, or a unique email standing in for one) stays editable.
  return (c.name === t.primary_key && c.readonly) || !!c.auto || (c.readonly && /_count$/.test(c.name)) || INTERNAL.test(c.name)
}

// width says how much of a form row a field needs: short values (numbers,
// yes/no, dates, choices) a quarter, text a half, long text all of it.
export function fieldWidth(c) {
  if (c.widget === 'textarea' || c.widget === 'json' || c.type === 'text') return 'width-100'
  if (['int', 'decimal', 'bool', 'date', 'time', 'enum'].includes(c.type) && c.type !== 'relation') return 'width-25 width-50-md width-100-xs'
  return 'width-50 width-100-sm'
}
