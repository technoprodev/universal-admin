<script setup>
import { nextTick, onMounted, ref } from 'vue'
import FieldInput from './FieldInput.vue'

// One cell of a list, changed in place: the column's own input, the size of
// the cell. Enter saves (Ctrl/⌘+Enter in a box of several lines), Esc puts
// the value back, and leaving the cell saves. The list does the saving.
const props = defineProps({ table: String, column: Object, value: null, error: String, id: String })
const emit = defineEmits(['save', 'cancel'])
const draft = ref(props.value)
const root = ref(null)

onMounted(async () => {
  await nextTick()
  const el = root.value?.querySelector('input, select, textarea, button')
  el?.focus()
  // The cursor at the end, as a spreadsheet does on double-click: typing
  // adds to the value rather than replacing it.
  try {
    const n = el?.value?.length
    if (n) el.setSelectionRange(n, n)
  } catch {
    // date and number boxes have no cursor to place
  }
})

function onKey(e) {
  // A key the input used itself (picking a suggestion, closing its list).
  if (e.defaultPrevented || e.isComposing) return
  if (e.key === 'Escape') {
    e.preventDefault()
    emit('cancel')
  } else if (e.key === 'Enter' && (e.target.tagName !== 'TEXTAREA' || e.ctrlKey || e.metaKey)) {
    e.preventDefault()
    emit('save', draft.value)
  }
}

function onLeave(e) {
  if (!root.value?.contains(e.relatedTarget)) emit('save', draft.value, true) // true: by leaving
}
</script>

<template>
  <div ref="root" data-cell-editor @keydown="onKey" @focusout="onLeave" @click.stop @dblclick.stop>
    <FieldInput :id="id" :table="table" :column="column" v-model="draft" :error="error" compact />
  </div>
</template>
