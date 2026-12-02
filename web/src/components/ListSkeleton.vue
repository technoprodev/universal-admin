<script setup>
// A list while it loads: its own shape, the real column names, a bar per
// cell, so nothing jumps when the rows arrive. For table lists and views.
defineProps({ columns: { type: Array, required: true }, rows: { type: Number, default: 8 } })
</script>

<template>
  <div class="overflow-hidden bg-raised border border-subtle rounded-8" aria-busy="true" inert>
    <table class="table table-compact text-body-2">
      <thead>
        <tr><th v-for="c in columns" :key="c.key" class="text-nowrap text-body-3 font-weight-500 text-muted text-left">{{ c.label }}</th></tr>
      </thead>
      <tbody class="skeleton">
        <tr v-for="i in rows" :key="i"><td v-for="(c, j) in columns" :key="c.key" class="text-nowrap"><span>{{ ['Placeholder', 'Longer text', 'Short'][(i + j) % 3] }}</span></td></tr>
      </tbody>
    </table>
  </div>
</template>
