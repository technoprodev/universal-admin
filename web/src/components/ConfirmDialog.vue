<script setup>
import { ref } from 'vue'

// ask(title, message, action) opens the dialog and resolves true when the
// user confirms. Esc or a click outside means no.
const el = ref(null)
const title = ref('')
const message = ref('')
const action = ref('')
let resolve = () => {}

function ask(t, m, a = 'Delete') {
  title.value = t
  message.value = m
  action.value = a
  el.value.showModal()
  return new Promise((r) => (resolve = r))
}

function done(yes) {
  resolve(yes)
  resolve = () => {}
  if (el.value.open) el.value.close()
}

defineExpose({ ask })
</script>

<template>
  <dialog ref="el" closedby="any" class="dialog bg-raised rounded-8 padding-24 width-90-sm" style="max-width: 440px" @close="done(false)">
    <div class="h5 font-weight-600 text-primary margin-bottom-8">{{ title }}</div>
    <p class="text-body-2 text-secondary margin-bottom-20" style="white-space: pre-wrap; overflow-wrap: anywhere">{{ message }}</p>
    <div class="flex flex-justify-end flex-gap-8">
      <button type="button" class="button bg-surface border-subtle text-primary padding-x-16" @click="done(false)">Cancel</button>
      <button type="button" class="button bg-red-1 border-red-1 text-white padding-x-16 font-weight-600" autofocus @click="done(true)">{{ action }}</button>
    </div>
  </dialog>
</template>
