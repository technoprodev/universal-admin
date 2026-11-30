<script setup>
import { ref } from 'vue'
import Icon from './Icon.vue'

// Copies a value (an email, a phone number) and says so for a moment.
const props = defineProps({ value: String, label: String })
const done = ref(false)
async function copy() {
  try {
    await navigator.clipboard.writeText(props.value)
    done.value = true
    setTimeout(() => (done.value = false), 1500)
  } catch {
    // Without clipboard access (plain http), the value can still be selected.
  }
}
</script>

<template>
  <button type="button" class="inline-flex flex-items-center flex-justify-center size-32px shrink-0 rounded-4 bg-transparent border-transparent cursor-pointer hover-bg-surface" :class="done ? 'text-green-dark-1' : 'text-muted hover-text-primary'" :aria-label="(done ? 'Copied ' : 'Copy ') + (label || 'value')" :title="done ? 'Copied' : 'Copy'" @click.stop="copy">
    <Icon :name="done ? 'check' : 'copy'" :size="16" />
  </button>
</template>
