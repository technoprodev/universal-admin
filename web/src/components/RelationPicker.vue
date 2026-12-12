<script setup>
import { computed, ref, watch, onMounted, onBeforeUnmount } from 'vue'
import { api } from '../api.js'
import { rememberLabel, knownLabel, fetchLabels } from '../state.js'
import Icon from './Icon.vue'

// Picks rows of the table a relation column points to. One value, or many
// with `multiple` (a filter: "outlet is Downtown or Airport"). Small tables
// load in one go and filter as you type; big ones ask the server per search.
const props = defineProps({
  table: { type: String, required: true }, // the table that has the column
  column: { type: Object, required: true },
  modelValue: null,
  multiple: Boolean,
  allowNone: Boolean, // offer "None" (null), for filters on a nullable column
  counts: Object, // rows per value, for filters: {"5": 12, "null": 3}
  inputId: String,
  invalid: Boolean,
  disabled: Boolean,
  // In a list's cell: the suggestions float above the page, so the list's
  // sideways scrolling neither cuts them off nor has to stop (which would
  // throw it back to its left edge).
  floating: Boolean,
})
const emit = defineEmits(['update:modelValue'])

const query = ref('')
const options = ref([])
const complete = ref(false) // every option is loaded, so filter locally
const open = ref(false)
const box = ref(null) // the field the suggestions hang from
const place = ref({}) // where floating suggestions sit on the screen

// placeList puts floating suggestions under the field (above it when there's
// more room there), at least 240px wide and inside the window.
function placeList() {
  const r = box.value?.getBoundingClientRect()
  if (!r) return
  const width = Math.max(r.width, 240)
  const left = Math.max(8, Math.min(r.left, innerWidth - width - 8))
  const below = innerHeight - r.bottom
  const up = below < 280 && r.top > below
  place.value = { left: left + 'px', width: width + 'px', ...(up ? { bottom: innerHeight - r.top + 4 + 'px' } : { top: r.bottom + 4 + 'px' }) }
}
function follow(on) {
  const f = on ? addEventListener : removeEventListener
  f('scroll', placeList, true)
  f('resize', placeList)
}
watch(open, (o) => {
  if (!props.floating) return
  if (o) placeList()
  follow(o)
})
onBeforeUnmount(() => follow(false))
const active = ref(0)
const loading = ref(false)
let all = []
let timer

const values = computed(() => {
  if (props.multiple) return Array.isArray(props.modelValue) ? props.modelValue : []
  return props.modelValue === null || props.modelValue === undefined || props.modelValue === '' ? [] : [props.modelValue]
})

function label(v) {
  if (v === null) return 'None'
  return knownLabel(props.table, props.column.name, v) ?? String(v)
}

// keyOf is the row's key, shown beside its name as "#12" (as search
// results show it) so two rows with the same name can be told apart before
// saving; nothing when the name is the key.
function keyOf(v, name = label(v)) {
  return v === null || v === undefined || String(v) === name ? '' : '#' + v
}

async function load(q) {
  loading.value = true
  try {
    const res = await api.options(props.table, props.column.name, { q })
    for (const o of res.options) rememberLabel(props.table, props.column.name, o.value, o.label)
    if (!q && !res.more) {
      all = res.options
      complete.value = true
    }
    options.value = res.options
  } finally {
    loading.value = false
  }
}

function filtered() {
  const q = query.value.trim().toLowerCase()
  let list = complete.value ? all.filter((o) => !q || o.label.toLowerCase().includes(q) || String(o.value).toLowerCase() === q) : options.value
  if (props.allowNone && (!q || 'none'.includes(q))) list = [{ value: null, label: 'None' }, ...list]
  return list
}
const shown = computed(() => (open.value ? filtered() : []))

// Closed, a single picker reads like a filled field: the chosen row's name.
// Open, it is a search box with that name as the placeholder.
const shownText = computed(() => (open.value || props.multiple ? query.value : values.value.length ? label(values.value[0]) : ''))

watch(query, (q) => {
  active.value = 0
  if (complete.value) return
  clearTimeout(timer)
  timer = setTimeout(() => load(q.trim()), 200)
})

onMounted(() => fetchLabels(props.table, props.column.name, values.value).catch(() => {}))
watch(values, (v) => fetchLabels(props.table, props.column.name, v).catch(() => {}))

async function focus() {
  if (props.disabled) return
  open.value = true
  if (!complete.value && !options.value.length) await load('')
}

function isPicked(v) {
  return values.value.some((x) => String(x) === String(v) && (x === null) === (v === null))
}

function pick(o) {
  if (props.multiple) {
    const next = isPicked(o.value) ? values.value.filter((x) => !(String(x) === String(o.value) && (x === null) === (o.value === null))) : [...values.value, o.value]
    emit('update:modelValue', next)
  } else {
    emit('update:modelValue', o.value)
    open.value = false
    query.value = ''
  }
}

function unpick(v) {
  if (props.multiple) emit('update:modelValue', values.value.filter((x) => x !== v))
  else emit('update:modelValue', null)
}

function key(e) {
  const list = shown.value
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    open.value = true
    active.value = Math.min(list.length - 1, active.value + 1)
  } else if (e.key === 'ArrowUp') {
    e.preventDefault()
    active.value = Math.max(0, active.value - 1)
  } else if (e.key === 'Enter' && open.value && list[active.value]) {
    e.preventDefault()
    pick(list[active.value])
  } else if (e.key === 'Escape') {
    if (open.value) e.preventDefault() // closing the list, not leaving the field
    open.value = false
  } else if (e.key === 'Backspace' && !query.value && values.value.length && props.multiple) {
    unpick(values.value[values.value.length - 1])
  }
}

function blur(e) {
  if (!e.currentTarget.contains(e.relatedTarget)) {
    open.value = false
    query.value = ''
  }
}
</script>

<template>
  <div class="relative" @focusout="blur">
    <div ref="box" class="field flex flex-items-center flex-gap-4 padding-y-4 height-auto" :class="multiple ? 'flex-wrap' : ''" :aria-invalid="invalid ? 'true' : null" style="min-height: 40px">
      <span
        v-for="v in multiple ? values : []"
        :key="String(v)"
        class="inline-flex flex-items-center flex-gap-4 text-nowrap height-24px padding-x-8 rounded-4 text-body-3 font-weight-500 bg-primary-light-1 text-primary-dark-1"
      >
        {{ label(v) }}
        <button type="button" class="inline-flex bg-transparent border-none padding-0 cursor-pointer text-primary-dark-1" :aria-label="'Remove ' + label(v)" @click="unpick(v)">
          <Icon name="close" :size="12" />
        </button>
      </span>
      <input
        :id="inputId"
        :value="shownText"
        @input="query = $event.target.value"
        class="field field-bare grow-1 min-width-0"
        style="min-width: 80px"
        role="combobox"
        :aria-expanded="open"
        autocomplete="off"
        :disabled="disabled"
        :placeholder="!multiple && values.length ? label(values[0]) : multiple && values.length ? '' : disabled ? '' : 'Search ' + column.label.toLowerCase()"
        @focus="focus"
        @click="focus"
        @keydown="key"
      >
      <span v-if="!multiple && values.length && !open && keyOf(values[0])" class="shrink-0 text-body-3 text-muted text-ellipsis" style="max-width: 40%" data-mono :title="'Key ' + values[0]">{{ keyOf(values[0]) }}</span>
      <button v-if="!multiple && values.length && !disabled" type="button" class="inline-flex bg-transparent border-none padding-0 cursor-pointer text-muted hover-text-primary" aria-label="Clear" @click="unpick(values[0])">
        <Icon name="close" :size="16" />
      </button>
    </div>
    <div
      v-if="open"
      data-suggest
      class="z-4 padding-4 bg-raised border border-subtle rounded-8 shadow-3"
      :class="floating ? 'fixed' : 'absolute left-0 right-0'"
      :style="floating ? place : { top: 'calc(100% + 4px)' }"
      role="listbox"
      :aria-multiselectable="multiple"
    >
      <button
        v-for="(o, i) in shown"
        :key="String(o.value)"
        type="button"
        role="option"
        :aria-selected="i === active"
        class="flex flex-items-center flex-gap-8 width-100 text-left bg-transparent border-none padding-x-12 padding-y-8 rounded-4 cursor-pointer text-body-2 text-primary hover-bg-surface"
        @mousedown.prevent
        @click="pick(o)"
        @mouseenter="active = i"
      >
        <span class="inline-flex" style="width: 16px">
          <Icon v-if="isPicked(o.value)" name="check" :size="16" />
        </span>
        <span class="grow-1 min-width-0 text-nowrap text-ellipsis" :class="o.value === null ? 'text-muted' : ''">{{ o.label }}</span>
        <span v-if="keyOf(o.value, o.label)" class="shrink-0 text-body-3 text-muted text-ellipsis" style="max-width: 45%" data-mono>{{ keyOf(o.value, o.label) }}</span>
        <span v-if="counts && counts[String(o.value)] !== undefined" class="shrink-0 text-body-3 text-muted">{{ counts[String(o.value)].toLocaleString() }}</span>
      </button>
      <p v-if="!shown.length" class="text-body-3 text-muted padding-x-12 padding-y-8">{{ loading ? 'Searching...' : 'Nothing matches.' }}</p>
      <p v-else-if="!complete && options.length >= 100" class="text-body-4 text-muted padding-x-12 padding-y-4">Showing the first 100. Type to narrow down.</p>
    </div>
  </div>
</template>
