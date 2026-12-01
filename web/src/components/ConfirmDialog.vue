<script setup>
import { ref } from 'vue'

// ask(title, message, action, danger, typed) opens the dialog and resolves
// true when the user confirms. Esc or a click outside means no. The action
// is red when it destroys something (the default), brand-colored otherwise.
// With typed, the action waits until that word is typed, for what can't be
// undone at all.
const el = ref(null)
const title = ref('')
const message = ref('')
const action = ref('')
const danger = ref(true)
const typed = ref('')
const typing = ref('')
let resolve = () => {}

function ask(t, m, a = 'Delete', d = true, word = '') {
  title.value = t
  message.value = m
  action.value = a
  danger.value = d
  typed.value = word
  typing.value = 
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
    <div v-if="typed" class="margin-bottom-20">
      <label for="confirm-typed" class="block text-body-2 text-primary margin-bottom-4">Type <code>{{ typed }}</code> to confirm</label>
      <input id="confirm-typed" v-model="typing" class="field" autocomplete="off" spellcheck="false" @keydown.enter.prevent="typing === typed && done(true)">
    </div>
    <div class="flex flex-justify-end flex-gap-8">
      <button type="button" class="button bg-surface border-subtle text-primary padding-x-16" @click="done(false)">Cancel</button>
      <button type="button" class="button text-white padding-x-16 font-weight-600" :class="danger ? 'bg-red-1 border-red-1' : 'bg-primary-1 border-primary-1 hover-bg-primary-2'" :autofocus="!typed" :disabled="!!typed && typing !== typed" data-confirm @click="done(true)">{{ action }}</button>
    </div>
  </dialog>
</template>
