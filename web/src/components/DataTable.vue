<script setup>
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import CellValue from './CellValue.vue'
import CellEditor from './CellEditor.vue'
import Icon from './Icon.vue'
import { rememberLabel, toast } from '../state.js'

// A list of rows. columns: [{ key, label, type, options, relation }].
// rowLink(row) gives the page a row opens, or null. primaryKey's column
// reads as an id (code font, muted); display's, the row's name, stands out.
const props = defineProps({
  columns: Array,
  rows: Array,
  sort: Object,
  sortable: { type: Boolean, default: true },
  selectable: Boolean,
  selected: { type: Set, default: () => new Set() },
  rowLink: Function,
  primaryKey: String,
  display: String,
  label: String,
  // Changing a cell in place: editable(column) says which can be, whyNot(column)
  // why one can't (said on a double-click), and saveCell(row, key, value)
  // saves one (it throws the server's refusal).
  table: String,
  editable: Function,
  whyNot: Function,
  saveCell: Function,
})
const emit = defineEmits(['sort', 'toggle', 'toggle-all'])
const router = useRouter()

const allSelected = computed(() => props.rows.length > 0 && props.rows.every((r) => props.selected.has(r.id)))
const numeric = (c) => (c.type === 'int' || c.type === 'decimal') && c.key !== props.primaryKey

function sortBy(key) {
  const desc = props.sort?.column === key ? !props.sort.desc : false
  emit('sort', { column: key, desc })
}

function ariaSort(key) {
  if (props.sort?.column !== key) return 'none'
  return props.sort.desc ? 'descending' : 'ascending'
}

// Double-click a cell to change it, on a screen with a mouse only: on a
// touch screen a row is a card, and tapping it opens the form.
const mouse = typeof window !== 'undefined' && !!window.matchMedia?.('(hover: hover) and (pointer: fine)').matches
const canEdit = (c) => mouse && !!props.saveCell && !!props.editable?.(c)
// When any cell can be changed, every click waits a moment before opening the
// row: a double-click on a cell that can't be changed then stays on the list
// and says why, instead of the first click opening the row.
const anyEditable = computed(() => props.columns.some(canEdit))
const editing = ref(null) // { id, key, error, saving }
const saved = ref('') // the cell just saved, lit for a moment
const cellKey = (row, c) => row.id + '\u0000' + c.key
const isEditing = (row, c) => editing.value?.id === row.id && editing.value?.key === c.key
let clickTimer = 0
let closedAt = 0

function open(row, e) {
  const to = props.rowLink?.(row)
  if (!to) return
  if (e.target.closest('a, button, input, label, select, textarea, [data-cell-editor]')) return
  // A click that ends a change (leaving the cell) doesn't also open the row.
  if (editing.value || Date.now() - closedAt < 400) return
  if (e.metaKey || e.ctrlKey) return window.open(router.resolve(to).href, '_blank')
  // In a list whose cells can be changed, wait a moment: a second click changes it.
  if (!anyEditable.value) return router.push(to)
  clearTimeout(clickTimer)
  if (e.detail % 2 === 1) clickTimer = setTimeout(() => router.push(to), 250)
}

// A link in a cell that can be changed (a relation's name) waits a moment
// too, so a double-click changes the cell instead of following the link.
// A click with Ctrl/Cmd still opens it in a new tab at once; the delayed
// click is let through (it has no click count).
function linkClick(e, c) {
  const a = e.target.closest('a')
  if (!a || !canEdit(c) || e.detail === 0 || e.metaKey || e.ctrlKey || e.shiftKey) return
  e.preventDefault()
  clearTimeout(clickTimer)
  if (e.detail % 2 === 1) clickTimer = setTimeout(() => a.click(), 250)
}

// The cell keeps the width it has, so the other columns don't move; its
// input fills it (app.css gives dates and relations the room they need).
function startEdit(row, c, e) {
  if (!anyEditable.value) return
  clearTimeout(clickTimer)
  window.getSelection?.()?.removeAllRanges() // the double-click selected a word
  if (!canEdit(c)) {
    const why = props.whyNot?.(c)
    if (why) toast(why)
    return
  }
  if (c.relation && row.labels?.[c.key] !== undefined) rememberLabel(props.table, c.key, row.values[c.key], row.labels[c.key])
  const width = e?.currentTarget?.getBoundingClientRect().width
  editing.value = { id: row.id, key: c.key, error: '', saving: false, width }
}

// leaving: the change ended by clicking elsewhere, and that click mustn't
// also open a row.
function close(leaving = false) {
  editing.value = null
  if (leaving) closedAt = Date.now()
}

async function save(row, c, value, leaving) {
  const ed = editing.value
  if (!ed || ed.saving || !isEditing(row, c)) return
  if (JSON.stringify(value ?? null) === JSON.stringify(row.values[c.key] ?? null)) return close(leaving)
  ed.saving = true
  try {
    await props.saveCell(row, c.key, value)
    close(leaving)
    const k = cellKey(row, c)
    saved.value = k
    setTimeout(() => saved.value === k && (saved.value = ''), 1200)
  } catch (err) {
    ed.error = err.fields?.[c.key] || err.message
    ed.saving = false
  }
}
</script>

<template>
  <div class="relative overflow-x-auto bg-raised border border-subtle rounded-8" tabindex="0" role="region" :aria-label="label">
    <!-- On a phone, rows become cards only when there are too many columns to fit; one or two stay a plain table. -->
    <!-- With no rows, a phone shows only the message: its cards have no header
         row to show, so the empty table would only add space above it. -->
    <table class="table table-compact table-hovered text-body-2" :class="{ 'table-stack-sm': columns.length > 2, 'hidden-sm': !rows.length }" role="table">
      <thead role="rowgroup">
        <tr role="row">
          <th v-if="selectable" role="columnheader" class="th-shrink">
            <label class="check-fill">
              <input type="checkbox" :checked="allSelected" :aria-label="allSelected ? 'Unselect all rows' : 'Select all rows on this page'" @change="emit('toggle-all', !allSelected)">
              <i></i>
            </label>
          </th>
          <th v-for="c in columns" :key="c.key" role="columnheader" class="text-nowrap text-body-3 font-weight-500 text-muted" :class="numeric(c) ? 'text-right' : 'text-left'">
            <button
              v-if="sortable"
              type="button"
              :aria-sort="ariaSort(c.key)"
              class="inline-flex flex-items-center flex-gap-4 bg-transparent border-none padding-0 cursor-pointer text-muted hover-text-primary font-weight-500"
              @click="sortBy(c.key)"
            >
              {{ c.label }}
              <Icon v-if="c.hidden_by_default" name="eye-off" :size="12" class="text-muted shrink-0" title="Hidden by default: dev mode shows it" aria-label="hidden by default" />
              <Icon v-if="sort?.column === c.key" :name="sort.desc ? 'down' : 'up'" :size="12" />
            </button>
            <span v-else class="inline-flex flex-items-center flex-gap-4">{{ c.label }} <Icon v-if="c.hidden_by_default" name="eye-off" :size="12" class="text-muted shrink-0" title="Hidden by default: dev mode shows it" aria-label="hidden by default" /></span>
          </th>
        </tr>
      </thead>
      <tbody role="rowgroup">
        <tr v-for="(row, i) in rows" :key="row.id ?? i" role="row" :class="rowLink && rowLink(row) ? 'cursor-pointer' : ''" @click="open(row, $event)">
          <td v-if="selectable" role="cell" class="th-shrink">
            <label class="check-fill">
              <input type="checkbox" :checked="selected.has(row.id)" :aria-label="'Select row ' + row.id" @change="emit('toggle', row.id)">
              <i></i>
            </label>
          </td>
          <td
            v-for="(c, ci) in columns"
            :key="c.key"
            role="cell"
            :data-editable="canEdit(c) ? '' : null"
            :data-editing="isEditing(row, c) ? c.widget : null"
            :style="isEditing(row, c) && editing.width ? { width: editing.width + 'px' } : null"
            :data-saved="saved === cellKey(row, c) ? '' : null"
            :title="canEdit(c) && !isEditing(row, c) ? 'Double-click to change' : null"
            @click.capture="linkClick($event, c)"
            @dblclick="startEdit(row, c, $event)"
            :data-label="ci === 0 ? null : c.label"
            :class="[ci === 0 ? 'equal' : '', c.key === primaryKey ? 'text-muted' : c.key === display ? 'text-primary font-weight-500' : 'text-secondary', numeric(c) ? 'text-right' : '', ['date', 'datetime', 'time'].includes(c.type) ? 'text-nowrap' : '']"
            :data-clip="c.type === 'text' || c.type === 'json' || c.type === 'string' ? '' : null"
            :data-mono="c.type === 'json' || c.key === primaryKey ? '' : null"
            :data-num="numeric(c) ? '' : null"
          >
            <CellEditor v-if="isEditing(row, c)" :id="'cell-' + c.key" :table="table" :column="c" :value="row.values[c.key]" :error="editing.error" @save="(v, leaving) => save(row, c, v, leaving)" @cancel="close()" />
            <CellValue v-else :col="c" :value="row.values[c.key]" :label="row.labels?.[c.key]" :row="row.values" link />
          </td>
        </tr>
      </tbody>
    </table>
    <slot name="empty" v-if="!rows.length" />
  </div>
</template>
