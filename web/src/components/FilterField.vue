<script setup>
import { computed } from 'vue'
import RelationPicker from './RelationPicker.vue'

// One filter, shaped by the column's filter kind. Values match the API:
// contains "text", range {min, max}, equals value, in [values].
// counts, when known, says how many rows each choice has: [{value, count}].
const props = defineProps({ table: String, column: Object, modelValue: null, id: String, counts: Array })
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

const countOf = (v) => props.counts?.find((x) => String(x.value) === String(v))?.count
const countMap = computed(() => (props.counts ? Object.fromEntries(props.counts.map((x) => [String(x.value), x.count])) : null))
const n = (v) => (countOf(v) === undefined ? '' : ` (${countOf(v).toLocaleString()})`)

const equalsBool = computed({
  get: () => (props.modelValue === true ? 'yes' : props.modelValue === false ? 'no' : ''),
  set: (v) => emit('update:modelValue', v === 'yes' ? true : v === 'no' ? false : undefined),
})
</script>

<template>
  <div>
    <input v-if="c.filter === 'contains'" :id="id" class="field field-sm" type="search" :value="modelValue ?? ''" placeholder="Contains..." @input="emit('update:modelValue', $event.target.value)">

    <!-- "From" and "To" sit inside the boxes: a phone shows an empty date
         field as a blank box, with no hint of what goes in it. -->
    <div v-else-if="c.filter === 'range'" class="flex flex-items-center flex-gap-8">
      <label v-for="edge in ['min', 'max']" :key="edge" class="relative block grow-1 min-width-0">
        <span class="absolute top-0 bottom-0 left-0 flex flex-items-center text-body-3 text-muted" style="padding-left: 12px; pointer-events: none">{{ edge === 'min' ? 'From' : 'To' }}</span>
        <input
          :id="edge === 'min' ? id : null"
          class="field field-sm"
          style="padding-left: 48px"
          :type="rangeType"
          :inputmode="rangeType === 'text' ? 'decimal' : null"
          :value="modelValue?.[edge] ?? ''"
          :aria-label="(edge === 'min' ? 'From' : 'To') + ' ' + c.label.toLowerCase()"
          @change="setRange(edge, $event.target.value)"
        >
      </label>
    </div>

    <select v-else-if="c.filter === 'equals' && c.type === 'bool'" :id="id" v-model="equalsBool" class="field field-sm">
      <option value="">Any</option>
      <option value="yes">Yes{{ n(true) }}</option>
      <option value="no">No{{ n(false) }}</option>
    </select>

    <input v-else-if="c.filter === 'equals'" :id="id" class="field field-sm" :value="modelValue ?? ''" placeholder="Exactly..." @change="emit('update:modelValue', $event.target.value || undefined)">

    <RelationPicker v-else-if="c.filter === 'in' && c.relation" :table="table" :column="c" :model-value="modelValue || []" multiple :allow-none="c.nullable" :input-id="id" :counts="countMap" @update:model-value="emit('update:modelValue', $event)" />

    <div v-else-if="c.filter === 'in'" class="flex flex-column flex-gap-8">
      <label v-for="o in c.options" :key="String(o.value)" class="check-fill text-body-2">
        <input type="checkbox" :checked="(modelValue || []).some((x) => String(x) === String(o.value))" @change="toggleOption(o.value)">
        <i></i>
        <span class="margin-left-8">{{ o.label }}</span>
        <span v-if="countOf(o.value) !== undefined" class="margin-left-auto text-body-3 text-muted">{{ countOf(o.value).toLocaleString() }}</span>
      </label>
      <p v-if="!c.options?.length" class="text-body-3 text-muted">No choices are known for this column.</p>
    </div>
  </div>
</template>
