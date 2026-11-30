<script setup>
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import CellValue from './CellValue.vue'
import Icon from './Icon.vue'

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

function open(row, e) {
  const to = props.rowLink?.(row)
  if (!to) return
  if (e.target.closest('a, button, input, label')) return
  if (e.metaKey || e.ctrlKey) window.open(router.resolve(to).href, '_blank')
  else router.push(to)
}
</script>

<template>
  <div class="relative overflow-x-auto bg-raised border border-subtle rounded-8" tabindex="0" role="region" :aria-label="label">
    <!-- On a phone, rows become cards only when there are too many columns to fit; one or two stay a plain table. -->
    <table class="table table-compact table-hovered text-body-2" :class="{ 'table-stack-sm': columns.length > 2 }" role="table">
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
              <Icon v-if="sort?.column === c.key" :name="sort.desc ? 'down' : 'up'" :size="12" />
            </button>
            <span v-else>{{ c.label }}</span>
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
            :data-label="ci === 0 ? null : c.label"
            :class="[ci === 0 ? 'equal' : '', c.key === primaryKey ? 'text-muted' : c.key === display ? 'text-primary font-weight-500' : 'text-secondary', numeric(c) ? 'text-right' : '', ['date', 'datetime', 'time'].includes(c.type) ? 'text-nowrap' : '']"
            :data-clip="c.type === 'text' || c.type === 'json' || c.type === 'string' ? '' : null"
            :data-mono="c.type === 'json' || c.key === primaryKey ? '' : null"
            :data-num="numeric(c) ? '' : null"
          >
            <CellValue :col="c" :value="row.values[c.key]" :label="row.labels?.[c.key]" link />
          </td>
        </tr>
      </tbody>
    </table>
    <slot name="empty" v-if="!rows.length" />
  </div>
</template>
