<script setup>
import Icon from './Icon.vue'

// Procedures, functions and triggers, to read: one row each (its name, what
// it is, and a chevron that says it opens), opening on its code. The Setup
// page and a table's Structure page show them the same way.
defineProps({ items: { type: Array, required: true } }) // [{ name, kind, definition }]
</script>

<template>
  <details v-for="(r, i) in items" :key="r.kind + r.name" :class="{ 'border-top border-subtle': i }">
    <summary class="flex flex-items-center flex-gap-8 padding-x-16 padding-y-12 cursor-pointer text-body-2">
      <span class="grow-1 min-width-0 text-primary text-ellipsis" data-mono>{{ r.name }}</span>
      <span class="shrink-0 text-body-3 text-muted">{{ r.kind }}</span>
      <Icon name="down" :size="16" class="shrink-0 rotate-when-open text-muted" />
    </summary>
    <!-- The code's box lines up with the name above it. -->
    <pre class="bg-surface border border-subtle rounded-8 padding-12 margin-x-16 margin-bottom-12 text-body-3 overflow-auto" style="white-space: pre-wrap">{{ r.definition }}</pre>
  </details>
</template>
