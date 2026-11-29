<script setup>
// The small mark on the Setup page for a setting the config file set.
defineProps({ text: { type: String, default: 'config' } })
</script>

<template>
  <span class="inline-flex flex-items-center padding-x-4 rounded-4 text-body-4 font-weight-600 text-uppercase letter-spacing-1 bg-primary-light-1 text-primary-1 text-nowrap" style="height: 16px">{{ text }}</span>
</template>
