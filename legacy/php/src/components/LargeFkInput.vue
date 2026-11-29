<template>
  <div class="large-fk-wrap" ref="wrap">
    <input
      type="text"
      v-model="query"
      @input="onInput"
      @focus="onFocus"
      @keydown.down.prevent="moveDown"
      @keydown.up.prevent="moveUp"
      @keydown.enter.prevent="selectHighlighted"
      @keydown.escape="close"
      :placeholder="placeholder"
      autocomplete="off"
    />
    <ul v-if="open && results.length" class="dropdown">
      <li
        v-for="(opt, i) in results"
        :key="opt.value"
        :class="{ highlighted: i === highlighted }"
        @mousedown.prevent="select(opt)"
      >{{ opt.label }}</li>
    </ul>
    <div v-if="open && !results.length && query.length >= 2 && !searching" class="dropdown-empty">
      No results.
    </div>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue'
import { call } from '../api.js'

const props = defineProps({
  modelValue: { default: null },   // the FK id
  colDef:     { type: Object, required: true },
  tableName:  { type: String, required: true },
  // Optional: initial display label (provided in edit mode)
  initialLabel: { type: String, default: '' },
})

const emit = defineEmits(['update:modelValue'])

// Parse reference: 'outlets.id' → { table: 'outlets', col: 'id' }
const refParts     = props.colDef.reference?.split('.') ?? []
const refTable     = refParts[0] ?? ''
const displayParts = props.colDef.display?.split('.') ?? []
const displayCol   = displayParts[1] ?? ''

const query       = ref(props.initialLabel)
const results     = ref([])
const open        = ref(false)
const highlighted = ref(0)
const searching   = ref(false)
const placeholder = ref(props.initialLabel ? props.initialLabel : 'Search…')

let debounce = null

function onInput() {
  emit('update:modelValue', null)  // clear selected ID while typing
  clearTimeout(debounce)
  if (query.value.length < 2) { results.value = []; return }
  debounce = setTimeout(search, 250)
}

async function search() {
  if (!refTable) return
  searching.value = true
  try {
    const filters = displayCol ? { [displayCol]: query.value } : {}
    const res = await call('list', {
      table:    refTable,
      per_page: 20,
      filters,
    })
    results.value = res.data.map(row => ({
      value: row[refParts[1]],
      label: row[displayCol] ?? String(row[refParts[1]]),
    }))
    open.value = true
    highlighted.value = 0
  } catch {
    results.value = []
  } finally {
    searching.value = false
  }
}

function onFocus() {
  if (query.value.length >= 2) search()
}

function select(opt) {
  query.value = opt.label
  emit('update:modelValue', opt.value)
  open.value = false
}

function close() {
  open.value = false
}

function moveDown() {
  if (highlighted.value < results.value.length - 1) highlighted.value++
}
function moveUp() {
  if (highlighted.value > 0) highlighted.value--
}
function selectHighlighted() {
  if (results.value[highlighted.value]) select(results.value[highlighted.value])
}

// Click outside to close
import { onMounted, onUnmounted } from 'vue'
const wrap = ref(null)
function onClickOutside(e) {
  if (wrap.value && !wrap.value.contains(e.target)) close()
}
onMounted(() => document.addEventListener('mousedown', onClickOutside))
onUnmounted(() => document.removeEventListener('mousedown', onClickOutside))
</script>

<style scoped>
.large-fk-wrap { position: relative; }
.large-fk-wrap input { width: 100%; }

.dropdown, .dropdown-empty {
  position: absolute;
  top: 100%;
  left: 0;
  right: 0;
  background: #fff;
  border: 1px solid #d1d5db;
  border-top: none;
  border-radius: 0 0 6px 6px;
  z-index: 100;
  max-height: 200px;
  overflow-y: auto;
  box-shadow: 0 4px 12px rgba(0,0,0,.08);
}

.dropdown li {
  padding: 7px 10px;
  cursor: pointer;
  font-size: 13px;
  list-style: none;
}
.dropdown li:hover,
.dropdown li.highlighted { background: #eff6ff; }

.dropdown-empty { padding: 8px 10px; color: #9ca3af; font-size: 13px; }
</style>
