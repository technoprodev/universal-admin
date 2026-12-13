<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { state } from '../state.js'
import { trail, backTo } from '../back.js'
import { layout, path, sides, around, mostLinked } from '../diagram.js'
import Icon from '../components/Icon.vue'
import PageHeader from '../components/PageHeader.vue'

// Every table you can see, as a box of its columns, with a line for each
// link from a column to the row it points to. Tables others point to stand
// on the left. Hovering a table lights up its links; its name opens it.
// The Tables picker says what's drawn: all tables, or the picked ones and
// the tables within one or two links of them. A big database (over 30
// tables) starts on its most-linked table and one step out; clicking a
// table's name moves the pick there, its arrow opens it; Reset goes back.
const HEAD = 36 // a box's title row, in px
const ROW = 24 // each column's row

const allTables = computed(() => state.schema?.tables || [])
const big = computed(() => allTables.value.length > 30)
// picked holds the chosen tables; empty means all. steps is how far out
// from them to draw: 0, 1 or 2 links.
const route = useRoute()
const picked = ref(new Set())
const steps = ref(1)
const start = () => {
  picked.value = big.value ? new Set([mostLinked(allTables.value)]) : new Set()
  steps.value = 1
}
// Opened from a table's menu: that table, one link out.
const startOn = () => {
  const name = route.query.table
  if (name && allTables.value.some((t) => t.name === name)) {
    picked.value = new Set([name])
    steps.value = 1
  } else start()
}
watch([allTables, () => route.query.table], startOn, { immediate: true })
const back = computed(() => (trail(route.query).length ? backTo(trail(route.query), '') : null))
const atStart = computed(() => steps.value === 1 && (big.value ? picked.value.size === 1 && picked.value.has(mostLinked(allTables.value)) : picked.value.size === 0))
const focusing = computed(() => picked.value.size > 0)
const tables = computed(() => {
  if (!focusing.value) return allTables.value
  const keep = new Set()
  for (const name of picked.value) for (const n of around(allTables.value, name, steps.value)) keep.add(n)
  return allTables.value.filter((t) => keep.has(t.name))
})
const labelOf = (name) => allTables.value.find((t) => t.name === name)?.label || name
const pickedWords = computed(() => (picked.value.size === 1 ? labelOf([...picked.value][0]) : `${picked.value.size} tables`))
const pickerText = computed(() => (focusing.value ? pickedWords.value : `All ${allTables.value.length} tables`))
// The picker's list: a search, All tables, then each table to tick.
const pickerFilter = ref('')
const pickerList = computed(() => {
  const f = pickerFilter.value.trim().toLowerCase()
  return [...allTables.value].sort((a, b) => a.label.localeCompare(b.label)).filter((t) => !f || t.label.toLowerCase().includes(f) || t.name.includes(f))
})
function toggle(name) {
  const next = new Set(picked.value)
  next.has(name) ? next.delete(name) : next.add(name)
  picked.value = next
}
const only = (name) => (picked.value = new Set([name]))
const columnCount = computed(() => tables.value.reduce((n, t) => n + t.columns.length, 0))
// Big databases start with only keys and links, so the picture stays
// readable; one click shows every column.
const pickedAll = ref(null)
const allColumns = computed(() => pickedAll.value ?? columnCount.value <= 120)
const shown = (t) => (allColumns.value ? t.columns : t.columns.filter((c) => c.name === t.primary_key || c.relation))

// The boxes are drawn once to measure their widths, then placed.
const boxEls = {}
const sizes = ref({})
const placed = computed(() => layout(tables.value, sizes.value))
const ready = ref(false)
async function measure() {
  ready.value = false
  sizes.value = {}
  await nextTick()
  const next = {}
  for (const t of tables.value) next[t.name] = { w: Math.ceil(boxEls[t.name]?.offsetWidth || 200), h: HEAD + shown(t).length * ROW }
  sizes.value = next
  ready.value = true
}
onMounted(measure)
watch([tables, allColumns], measure)

// rowY is the middle of a column's row in its box, or of the title when the
// column isn't shown.
function rowY(t, name) {
  const i = shown(t).findIndex((c) => c.name === name)
  const box = placed.value.boxes[t.name]
  return box.y + (i < 0 ? HEAD / 2 : HEAD + i * ROW + ROW / 2)
}
const byName = computed(() => new Map(tables.value.map((t) => [t.name, t])))
const lines = computed(() => {
  if (!ready.value) return []
  const out = []
  for (const t of tables.value) {
    for (const c of shown(t)) {
      const target = c.relation && byName.value.get(c.relation.table)
      if (!target) continue
      const a = placed.value.boxes[t.name]
      const b = placed.value.boxes[target.name]
      const [from, to] = target === t ? [{ x: a.x + a.w, dir: 1 }, { x: a.x + a.w, dir: 1 }] : sides(a, b)
      out.push({
        key: `${t.name}.${c.name}`,
        tables: [t.name, target.name],
        d: path({ ...from, y: rowY(t, c.name) }, { ...to, y: rowY(target, c.relation.key) }),
      })
    }
  }
  return out
})

// Hovering a table lights up its lines and the tables at their other ends.
const hover = ref('')
const near = computed(() => {
  if (!hover.value) return null
  const s = new Set([hover.value])
  for (const l of lines.value) if (l.tables.includes(hover.value)) l.tables.forEach((n) => s.add(n))
  return s
})
const lit = (l) => hover.value && l.tables.includes(hover.value)

// Zoom: buttons, Ctrl or Cmd with the wheel, and Fit (the whole diagram in
// the window's width).
const zoom = ref(1)
const frame = ref(null)
const setZoom = (z) => (zoom.value = Math.min(1.5, Math.max(0.25, Math.round(z * 100) / 100)))
function fit() {
  const w = frame.value?.clientWidth || 800
  setZoom(Math.min(1, (w - 2) / placed.value.width))
}
function wheel(e) {
  if (!e.ctrlKey && !e.metaKey) return
  e.preventDefault()
  setZoom(zoom.value * (e.deltaY < 0 ? 1.1 : 0.9))
}
watch(ready, (r) => r && fit())
</script>

<template>
  <div>
    <router-link v-if="back" :to="back.to" class="a a-color-reset inline-flex flex-items-center flex-gap-4 text-body-3 text-secondary hover-text-primary margin-bottom-8">
      <Icon name="back" :size="14" /> {{ back.label }}
    </router-link>
    <PageHeader title="Diagram">
      <template v-if="focusing">{{ pickedWords }}{{ steps ? ` and the tables within ${steps === 1 ? 'one link' : 'two links'}` : ' only' }}: {{ tables.length }} of {{ allTables.length }} tables. Click a table's name to move there; its arrow opens it.</template>
      <template v-else>All {{ tables.length }} {{ tables.length === 1 ? 'table' : 'tables' }} and the links between them. Point at a table to follow its links; its name opens it.</template>
      <template #actions>
        <button type="button" popovertarget="diagram-tables" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface flex flex-items-center flex-gap-4 padding-x-12" style="max-width: 240px" :aria-label="'Tables: ' + pickerText">
          <Icon name="filter" :size="14" class="shrink-0" /><span class="text-nowrap text-ellipsis">{{ pickerText }}</span><Icon name="down" :size="14" class="shrink-0 text-muted" />
        </button>
        <div id="diagram-tables" popover class="menu padding-8 bg-raised border border-subtle rounded-8 shadow-3" style="width: 280px; max-height: 70vh; overflow-y: auto">
          <input v-model="pickerFilter" type="search" class="field field-sm margin-bottom-8" placeholder="Find a table" aria-label="Find a table">
          <label class="flex flex-items-center flex-gap-8 padding-x-8 padding-y-4 rounded-4 cursor-pointer text-body-2 text-primary hover-bg-surface"><input type="radio" :checked="!focusing" @change="picked = new Set()"> All tables</label>
          <div class="border-top border-subtle margin-y-4"></div>
          <label v-for="t in pickerList" :key="t.name" class="flex flex-items-center flex-gap-8 padding-x-8 padding-y-4 rounded-4 cursor-pointer text-body-2 text-primary hover-bg-surface"><input type="checkbox" :checked="picked.has(t.name)" @change="toggle(t.name)"> <span class="text-nowrap text-ellipsis">{{ t.label }}</span></label>
        </div>
        <div v-if="focusing" class="flex flex-items-center border border-subtle rounded-8 overflow-hidden" role="group" aria-label="How far">
          <button v-for="[n, word] in [[0, 'Just these'], [1, '+1 step'], [2, '+2 steps']]" :key="n" type="button" class="button button-sm border-none rounded-0 padding-x-12" :class="steps === n ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'bg-raised text-secondary'" :aria-pressed="steps === n" @click="steps = n">{{ word }}</button>
        </div>
        <button v-if="!atStart" type="button" class="button button-sm bg-transparent border-transparent text-primary-1 padding-x-8" @click="start">Reset</button>
        <div class="flex flex-items-center border border-subtle rounded-8 overflow-hidden" role="group" aria-label="Columns">
          <button type="button" class="button button-sm border-none rounded-0 padding-x-12" :class="allColumns ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'bg-raised text-secondary'" :aria-pressed="allColumns" @click="pickedAll = true">All columns</button>
          <button type="button" class="button button-sm border-none rounded-0 padding-x-12" :class="!allColumns ? 'bg-primary-light-1 text-primary-1 font-weight-600' : 'bg-raised text-secondary'" :aria-pressed="!allColumns" @click="pickedAll = false">Keys and links</button>
        </div>
        <div class="flex flex-items-center flex-gap-4">
          <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface padding-x-8" aria-label="Zoom out" @click="setZoom(zoom - 0.1)">−</button>
          <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface padding-x-8" style="min-width: 56px" aria-label="Fit the diagram to the window" @click="fit">{{ Math.round(zoom * 100) }}%</button>
          <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface padding-x-8" aria-label="Zoom in" @click="setZoom(zoom + 0.1)">+</button>
        </div>
      </template>
    </PageHeader>

    <p v-if="!tables.length" class="text-body-2 text-secondary">No tables to show.</p>
    <div v-else ref="frame" class="bg-surface border border-subtle rounded-8 overflow-auto" :style="{ height: `min(calc(100vh - 180px), ${Math.ceil(placed.height * zoom) + 2}px)`, minHeight: '240px' }" @wheel="wheel">
      <div class="relative" :style="{ width: placed.width * zoom + 'px', height: placed.height * zoom + 'px' }">
        <div class="absolute top-0 left-0" :style="{ width: placed.width + 'px', height: placed.height + 'px', transform: `scale(${zoom})`, transformOrigin: '0 0', visibility: ready ? 'visible' : 'hidden' }">
          <div
            v-for="t in tables"
            :key="t.name"
            :ref="(el) => (boxEls[t.name] = el)"
            class="absolute bg-raised border rounded-8 shadow-1 overflow-hidden"
            :class="hover === t.name ? 'border-primary-1' : 'border-subtle'"
            :style="{
              left: (ready ? placed.boxes[t.name]?.x : 0) + 'px',
              top: (ready ? placed.boxes[t.name]?.y : 0) + 'px',
              minWidth: '180px',
              maxWidth: '320px',
              opacity: near && !near.has(t.name) ? 0.35 : 1,
            }"
            @mouseenter="hover = t.name"
            @mouseleave="hover = ''"
          >
            <div v-if="focusing" class="flex flex-items-center border-bottom border-subtle" :class="picked.has(t.name) ? 'bg-primary-light-1' : 'bg-surface'" :style="{ height: HEAD + 'px' }">
              <button type="button" class="grow-1 min-width-0 flex flex-items-center flex-gap-8 padding-x-12 height-100 bg-transparent border-none cursor-pointer text-left hover-text-primary-1" :title="'Move to ' + t.label" @click="only(t.name)">
                <Icon name="table" :size="14" class="shrink-0 text-muted" />
                <span class="font-weight-600 text-body-2 text-primary text-nowrap text-ellipsis">{{ t.label }}</span>
                <span v-if="t.label.toLowerCase() !== t.name.replace(/_/g, ' ')" class="text-body-4 text-muted text-nowrap" data-mono>{{ t.name }}</span>
              </button>
              <router-link :to="'/t/' + t.name" class="a a-color-reset shrink-0 inline-flex flex-items-center padding-x-8 height-100 text-muted hover-text-primary-1" :title="'Open ' + t.label" :aria-label="'Open ' + t.label"><Icon name="right" :size="14" /></router-link>
            </div>
            <router-link v-else :to="'/t/' + t.name" class="a a-color-reset flex flex-items-center flex-gap-8 padding-x-12 border-bottom border-subtle bg-surface hover-text-primary-1" :style="{ height: HEAD + 'px' }" :title="'Open ' + t.label">
              <Icon name="table" :size="14" class="shrink-0 text-muted" />
              <span class="font-weight-600 text-body-2 text-primary text-nowrap text-ellipsis">{{ t.label }}</span>
              <span v-if="t.label.toLowerCase() !== t.name.replace(/_/g, ' ')" class="text-body-4 text-muted text-nowrap" data-mono>{{ t.name }}</span>
            </router-link>
            <div v-for="c in shown(t)" :key="c.name" class="flex flex-items-center flex-gap-8 padding-x-12 text-body-3" :style="{ height: ROW + 'px' }">
              <span class="shrink-0 text-body-4 font-weight-700" style="width: 14px" :class="c.name === t.primary_key ? 'text-primary-1' : 'text-muted'" :title="c.name === t.primary_key ? 'Key' : c.relation ? 'Links to ' + c.relation.table : ''">{{ c.name === t.primary_key ? 'K' : c.relation ? '→' : '' }}</span>
              <span class="grow-1 text-nowrap text-ellipsis" :class="c.relation ? 'text-primary-1' : 'text-primary'" data-mono>{{ c.name }}</span>
              <span class="shrink-0 text-body-4 text-muted text-nowrap">{{ c.type }}</span>
            </div>
          </div>
          <!-- The lines go over the boxes: one that crosses a box shows it carries on. -->
          <svg class="absolute top-0 left-0" :width="placed.width" :height="placed.height" aria-hidden="true" style="overflow: visible; pointer-events: none">
            <path
              v-for="l in lines"
              :key="l.key"
              :d="l.d"
              fill="none"
              stroke="currentColor"
              :stroke-width="lit(l) ? 2 : 1.25"
              :class="lit(l) ? 'text-primary-1' : 'text-muted'"
              :style="{ opacity: hover && !lit(l) ? 0.12 : 0.55 }"
            />
          </svg>
        </div>
      </div>
    </div>
  </div>
</template>
