<script setup>
import { computed } from 'vue'
import RelationPicker from './RelationPicker.vue'
import { optionLabel } from '../format.js'

// One form input, picked by the column's widget.
const props = defineProps({
  table: { type: String, required: true },
  column: { type: Object, required: true },
  modelValue: null,
  error: String,
  id: String,
})
const emit = defineEmits(['update:modelValue'])

const describedBy = computed(() => (props.error ? props.id + '-error' : null))
const disabled = computed(() => props.column.readonly)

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
  <div>
    <label v-if="column.widget === 'toggle'" class="switch">
      <input type="checkbox" :id="id" :checked="!!modelValue" :disabled="disabled" :aria-describedby="describedBy" @change="emit('update:modelValue', $event.target.checked)">
      <i></i>
    </label>

    <RelationPicker
      v-else-if="column.widget === 'relation' && column.relation"
      :table="table"
      :column="column"
      :model-value="modelValue"
      :input-id="id"
      :invalid="!!error"
      :disabled="disabled"
      @update:model-value="emit('update:modelValue', $event)"
    />

    <select v-else-if="column.widget === 'select'" :id="id" v-model="selectValue" class="field" :disabled="disabled" :aria-invalid="error ? 'true' : null" :aria-describedby="describedBy">
      <option v-if="column.nullable || modelValue === null || modelValue === undefined" value="" :disabled="!column.nullable">{{ column.nullable ? 'None' : 'Choose...' }}</option>
      <option v-for="o in column.options" :key="String(o.value)" :value="String(o.value)">{{ o.label }}</option>
      <option v-if="modelValue !== null && modelValue !== undefined && !column.options?.some((o) => String(o.value) === String(modelValue))" :value="String(modelValue)">
        {{ optionLabel(column, modelValue) }} (not in the list)
      </option>
    </select>

    <textarea
      v-else-if="column.widget === 'textarea' || column.widget === 'json'"
      :id="id"
      v-model="text"
      class="field"
      rows="4"
      :data-mono="column.widget === 'json' ? '' : null"
      :disabled="disabled"
      :aria-invalid="error ? 'true' : null"
      :aria-describedby="describedBy"
    ></textarea>

    <input v-else-if="column.widget === 'number'" :id="id" v-model="number" class="field" type="text" :inputmode="column.type === 'int' ? 'numeric' : 'decimal'" :disabled="disabled" :aria-invalid="error ? 'true' : null" :aria-describedby="describedBy">

    <input v-else-if="column.widget === 'date'" :id="id" v-model="text" class="field" type="date" :disabled="disabled" :aria-invalid="error ? 'true' : null" :aria-describedby="describedBy">

    <input v-else-if="column.widget === 'datetime'" :id="id" v-model="datetime" class="field" type="datetime-local" :disabled="disabled" :aria-invalid="error ? 'true' : null" :aria-describedby="describedBy">

    <input v-else-if="column.widget === 'time'" :id="id" v-model="text" class="field" type="time" step="1" :disabled="disabled" :aria-invalid="error ? 'true' : null" :aria-describedby="describedBy">

    <div v-else-if="column.widget === 'none'" class="text-body-2 text-muted padding-y-8">{{ modelValue ?? '—' }}</div>

    <input v-else :id="id" v-model="text" class="field" :type="column.name.includes('email') ? 'email' : 'text'" :disabled="disabled" :aria-invalid="error ? 'true' : null" :aria-describedby="describedBy">

    <span v-if="error" :id="id + '-error'" class="error-message">{{ error }}</span>
  </div>
</template>
