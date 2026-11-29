<script setup>
// The small mark on the Setup page for a setting the config file set, or,
// muted, one guessed from names.
defineProps({ text: { type: String, default: 'config' }, muted: Boolean })
</script>

<template>
  <span
    class="inline-flex flex-items-center padding-x-4 rounded-4 text-body-4 font-weight-600 text-uppercase letter-spacing-1 text-nowrap"
    :class="muted ? 'bg-sunken text-secondary' : 'bg-primary-light-1 text-primary-1'"
    style="height: 16px"
  >{{ text }}</span>
</template>
