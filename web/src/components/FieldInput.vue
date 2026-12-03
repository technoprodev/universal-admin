<script setup>
import { computed, nextTick, ref } from 'vue'
import RelationPicker from './RelationPicker.vue'
import CellValue from './CellValue.vue'
import CopyButton from './CopyButton.vue'
import Icon from './Icon.vue'
import { optionLabel } from '../format.js'
import { knownLabel } from '../state.js'
import { imageURL, copyable, bgImage } from '../meaning.js'

// One form input, picked by the column's widget. A read-only column is
// plain text under its label, not a greyed-out box; an empty date waits as
// "Not set" until clicked, so blank fields don't look half filled in.
const props = defineProps({
  table: { type: String, required: true },
  column: { type: Object, required: true },
  modelValue: null,
  error: String,
  id: String,
  // In a list's cell: no copy button or picture beside the box, and an empty
  // date opens straight away instead of waiting as "Not set".
  compact: Boolean,
})
const emit = defineEmits(['update:modelValue'])

const describedBy = computed(() => (props.error ? props.id + '-error' : null))
const disabled = computed(() => props.column.readonly)
const empty = computed(() => props.modelValue === null || props.modelValue === undefined || props.modelValue === '')
const relationLabel = computed(() => (props.column.relation && !empty.value ? knownLabel(props.table, props.column.name, props.modelValue) : undefined))

const zonedTime = computed(() => /[+-]\d{2}(:?\d{2})?$|Z$/.test(String(props.modelValue ?? '')))
const dateLike = computed(() => ['date', 'datetime', 'time'].includes(props.column.widget))
const opened = ref(false)
const root = ref(null)
// Emptying a date sets it to nothing and shows "Not set" again.
function clearDate() {
  emit('update:modelValue', null)
  opened.value = false
}

async function openDate() {
  opened.value = true
  await nextTick()
  const el = root.value?.querySelector('input')
  el?.focus()
  el?.showPicker?.()
}

// JSON: checked as you type, formatted on request, and read as keys and
// values when it can't be changed.
const jsonError = computed(() => {
  if (props.column.widget !== 'json' || empty.value) return ''
  try {
    JSON.parse(String(props.modelValue))
    return ''
  } catch (e) {
    return 'Not valid JSON: ' + e.message.replace(/^JSON\.parse: /, '')
  }
})
function formatJSON() {
  try {
    emit('update:modelValue', JSON.stringify(JSON.parse(String(props.modelValue)), null, 2))
  } catch {
    // jsonError already says what's wrong
  }
}
const jsonFields = computed(() => {
  if (props.column.type !== 'json' || empty.value) return null
  try {
    const v = JSON.parse(String(props.modelValue))
    return v && typeof v === 'object' && !Array.isArray(v) ? Object.entries(v).map(([k, x]) => [k, typeof x === 'object' && x !== null ? JSON.stringify(x) : String(x)]) : null
  } catch {
    return null
  }
})

// Form inputs hold strings; these convert to and from the API's values.
const text = computed({
  get: () => (props.modelValue === null || props.modelValue === undefined ? '' : String(props.modelValue)),
  set: (v) => emit('update:modelValue', v === '' && props.column.nullable ? null : v),
})

// datetime-local wants "2024-12-31T23:59"; the API speaks "2024-12-31 23:59:00".
const datetime = computed({
  get: () => (props.modelValue ? String(props.modelValue).replace(' ', 'T').slice(0, 16) : ''),
  set: (v) => emit('update:modelValue', v ? v.replace('T', ' ') + ':00' : null),
})

const number = computed({
  get: () => (props.modelValue === null || props.modelValue === undefined ? '' : String(props.modelValue)),
  set: (v) => {
    if (v === '') return emit('update:modelValue', null)
    // Whole numbers go as numbers; decimals stay text so 0.1 + 0.2 never rounds.
    emit('update:modelValue', props.column.type === 'int' && /^-?\d+$/.test(v) ? Number(v) : v)
  },
})

const selectValue = computed({
  get: () => (props.modelValue === null || props.modelValue === undefined ? '' : String(props.modelValue)),
  set: (v) => {
    if (v === '') return emit('update:modelValue', null)
    const o = props.column.options.find((o) => String(o.value) === v)
    emit('update:modelValue', o ? o.value : v)
  },
})
</script>

<template>
  <div ref="root">
    <!-- Read-only: the value as text, a link for a link, "Not set" for nothing. -->
    <div v-if="disabled" :id="id" class="flex flex-items-center flex-gap-8 text-body-2 text-primary" style="min-height: 40px" data-readonly>
      <span v-if="imageURL(column, modelValue)" class="has-bg-img size-48px rounded-4 border border-subtle shrink-0"><span class="bg-img" :style="bgImage(modelValue)"></span></span>
      <dl v-if="jsonFields" class="margin-0 text-body-3 width-100">
        <div v-for="[k, v] in jsonFields" :key="k" class="flex flex-gap-8 padding-y-4 border-bottom border-subtle">
          <dt class="text-muted shrink-0" style="min-width: 120px" data-mono>{{ k }}</dt>
          <dd class="margin-0 text-secondary min-width-0" style="overflow-wrap: anywhere">{{ v }}</dd>
        </div>
      </dl>
      <span v-else class="min-width-0 text-pre-wrap" style="overflow-wrap: anywhere"><CellValue :col="column" :value="modelValue" :label="relationLabel" link full empty="Not set" /></span>
      <CopyButton v-if="copyable(column, modelValue)" :value="modelValue" :label="column.label" />
    </div>

    <button v-else-if="dateLike && empty && !opened && !compact" :id="id" type="button" class="field flex flex-items-center flex-justify-between text-left text-muted cursor-pointer" @click="openDate">
      Not set<Icon :name="column.widget === 'time' ? 'clock' : 'calendar'" :size="16" class="shrink-0" />
    </button>

    <label v-else-if="column.widget === 'toggle'" class="switch">
      <input type="checkbox" :id="id" :checked="!!modelValue" :aria-describedby="describedBy" @change="emit('update:modelValue', $event.target.checked)">
      <i></i>
    </label>

    <RelationPicker
      v-else-if="column.widget === 'relation' && column.relation"
      :table="table"
      :column="column"
      :model-value="modelValue"
      :input-id="id"
      :invalid="!!error"
      @update:model-value="emit('update:modelValue', $event)"
    />

    <select v-else-if="column.widget === 'select'" :id="id" v-model="selectValue" class="field" :aria-invalid="error ? 'true' : null" :aria-describedby="describedBy">
      <option v-if="column.nullable || modelValue === null || modelValue === undefined" value="" :disabled="!column.nullable">{{ column.nullable ? 'None' : 'Choose...' }}</option>
      <option v-for="o in column.options" :key="String(o.value)" :value="String(o.value)">{{ o.label }}</option>
      <option v-if="modelValue !== null && modelValue !== undefined && !column.options?.some((o) => String(o.value) === String(modelValue))" :value="String(modelValue)">
        {{ optionLabel(column, modelValue) }} (not in the list)
      </option>
    </select>

    <template v-else-if="column.widget === 'json'">
      <textarea :id="id" v-model="text" class="field" rows="6" data-mono spellcheck="false" :aria-invalid="error || jsonError ? 'true' : null" :aria-describedby="describedBy"></textarea>
      <div class="flex flex-items-center flex-gap-8 margin-top-4">
        <span v-if="jsonError" class="text-body-4 text-red-dark-1 grow-1">{{ jsonError }}</span>
        <span v-else class="grow-1"></span>
        <button v-if="!empty && !jsonError" type="button" class="a bg-transparent border-none padding-0 cursor-pointer text-body-4" @click="formatJSON">Format</button>
      </div>
    </template>

    <textarea v-else-if="column.widget === 'textarea'" :id="id" v-model="text" class="field" rows="4" :aria-invalid="error ? 'true' : null" :aria-describedby="describedBy"></textarea>

    <input v-else-if="column.widget === 'number'" :id="id" v-model="number" class="field" type="text" :inputmode="column.type === 'int' ? 'numeric' : 'decimal'" :aria-invalid="error ? 'true' : null" :aria-describedby="describedBy">

    <!-- A date that may be empty gets a ✕ to empty it again ("Not set"). -->
    <div v-else-if="column.widget === 'date'" class="flex flex-items-center flex-gap-4">
      <input :id="id" v-model="text" class="field" type="date" :aria-invalid="error ? 'true' : null" :aria-describedby="describedBy">
      <button v-if="column.nullable && !empty" type="button" class="inline-flex flex-items-center flex-justify-center size-32px shrink-0 rounded-4 bg-transparent border-transparent text-muted cursor-pointer hover-bg-surface hover-text-primary" :aria-label="'Clear ' + column.label" title="Clear" @click="clearDate"><Icon name="close" :size="16" /></button>
    </div>

    <!-- Stored in UTC, so typed in UTC; the label says so (Record.vue). -->
    <div v-else-if="column.widget === 'datetime'" class="flex flex-items-center flex-gap-4">
      <input :id="id" v-model="datetime" class="field" type="datetime-local" :aria-invalid="error ? 'true' : null" :aria-describedby="describedBy">
      <button v-if="column.nullable && !empty" type="button" class="inline-flex flex-items-center flex-justify-center size-32px shrink-0 rounded-4 bg-transparent border-transparent text-muted cursor-pointer hover-bg-surface hover-text-primary" :aria-label="'Clear ' + column.label" title="Clear" @click="clearDate"><Icon name="close" :size="16" /></button>
    </div>

    <div v-else-if="column.widget === 'time'" class="flex flex-items-center flex-gap-4">
      <!-- A time with its zone ("18:30:16+07", Postgres's timetz) can't be shown
           by the browser's time box, which would show blanks and save nothing:
           it's edited as text. -->
      <input v-if="zonedTime" :id="id" v-model="text" class="field" inputmode="numeric" placeholder="18:30:00+07" :aria-invalid="error ? 'true' : null" :aria-describedby="describedBy">
      <input v-else :id="id" v-model="text" class="field" type="time" step="1" :aria-invalid="error ? 'true' : null" :aria-describedby="describedBy">
      <button v-if="column.nullable && !empty" type="button" class="inline-flex flex-items-center flex-justify-center size-32px shrink-0 rounded-4 bg-transparent border-transparent text-muted cursor-pointer hover-bg-surface hover-text-primary" :aria-label="'Clear ' + column.label" title="Clear" @click="clearDate"><Icon name="close" :size="16" /></button>
    </div>

    <div v-else-if="column.widget === 'none'" class="text-body-2 text-muted padding-y-8">{{ modelValue ?? '—' }}</div>

    <template v-else>
      <div class="flex flex-items-center flex-gap-4">
        <input :id="id" v-model="text" class="field" :type="column.name.includes('email') ? 'email' : 'text'" :aria-invalid="error ? 'true' : null" :aria-describedby="describedBy">
        <CopyButton v-if="!compact && copyable(column, modelValue)" :value="modelValue" :label="column.label" />
      </div>
      <span v-if="!compact && imageURL(column, modelValue)" class="block has-bg-img size-64px rounded-4 border border-subtle margin-top-8"><span class="bg-img" :style="bgImage(modelValue)"></span></span>
    </template>

    <span v-if="error" :id="id + '-error'" class="error-message">{{ error }}</span>
  </div>
</template>
