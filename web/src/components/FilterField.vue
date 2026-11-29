<script setup>
import { computed } from 'vue'
import RelationPicker from './RelationPicker.vue'

// One filter, shaped by the column's filter kind. Values match the API:
// contains "text", range {min, max}, equals value, in [values].
const props = defineProps({ table: String, column: Object, modelValue: null, id: String })
const emit = defineEmits(['update:modelValue'])

const c = computed(() => props.column)
const rangeType = computed(() => (c.value.type === 'date' ? 'date' : c.value.type === 'datetime' ? 'date' : c.value.type === 'time' ? 'time' : 'text'))

function setRange(edge, v) {
  const next = { ...(props.modelValue || {}) }
  next[edge] = v === '' ? undefined : c.value.type === 'int' && /^-?\d+$/.test(v) ? Number(v) : v
  emit('update:modelValue', next)
}

function toggleOption(v) {
  const list = Array.isArray(props.modelValue) ? props.modelValue : []
  const has = list.some((x) => String(x) === String(v))
  emit('update:modelValue', has ? list.filter((x) => String(x) !== String(v)) : [...list, v])
}

const equalsBool = computed({
  get: () => (props.modelValue === true ? 'yes' : props.modelValue === false ? 'no' : ''),
  set: (v) => emit('update:modelValue', v === 'yes' ? true : v === 'no' ? false : undefined),
})
</script>

<template>
  <div>
    <input v-if="c.filter === 'contains'" :id="id" class="field field-sm" type="search" :value="modelValue ?? ''" placeholder="Contains..." @input="emit('update:modelValue', $event.target.value)">

    <div v-else-if="c.filter === 'range'" class="flex flex-items-center flex-gap-8">
      <input :id="id" class="field field-sm grow-1 min-width-0" :type="rangeType" :inputmode="rangeType === 'text' ? 'decimal' : null" :value="modelValue?.min ?? ''" placeholder="From" aria-label="From" @change="setRange('min', $event.target.value)">
      <span class="text-muted text-body-3">to</span>
      <input class="field field-sm grow-1 min-width-0" :type="rangeType" :inputmode="rangeType === 'text' ? 'decimal' : null" :value="modelValue?.max ?? ''" placeholder="To" aria-label="To" @change="setRange('max', $event.target.value)">
    </div>

    <select v-else-if="c.filter === 'equals' && c.type === 'bool'" :id="id" v-model="equalsBool" class="field field-sm">
      <option value="">Any</option>
      <option value="yes">Yes</option>
      <option value="no">No</option>
    </select>

    <input v-else-if="c.filter === 'equals'" :id="id" class="field field-sm" :value="modelValue ?? ''" placeholder="Exactly..." @change="emit('update:modelValue', $event.target.value || undefined)">

    <RelationPicker v-else-if="c.filter === 'in' && c.relation" :table="table" :column="c" :model-value="modelValue || []" multiple :allow-none="c.nullable" :input-id="id" @update:model-value="emit('update:modelValue', $event)" />

    <div v-else-if="c.filter === 'in'" class="flex flex-column flex-gap-8">
      <label v-for="o in c.options" :key="String(o.value)" class="check-fill text-body-2">
        <input type="checkbox" :checked="(modelValue || []).some((x) => String(x) === String(o.value))" @change="toggleOption(o.value)">
        <i></i>
        <span class="margin-left-8">{{ o.label }}</span>
      </label>
      <p v-if="!c.options?.length" class="text-body-3 text-muted">No choices are known for this column.</p>
    </div>
  </div>
</template>
