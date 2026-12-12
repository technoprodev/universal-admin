<script setup>
// The top of every page: a title, a line under it, and actions on the right,
// with the same spacing everywhere.
defineProps({ title: String })
</script>

<template>
  <div class="flex flex-items-center flex-justify-between flex-gap-12 flex-wrap margin-bottom-20">
    <div class="min-width-0">
      <h1 class="h5 font-weight-700 text-primary text-ellipsis">{{ title }}</h1>
      <p v-if="$slots.default" class="text-body-3 text-muted margin-top-4">
        <slot />
      </p>
    </div>
    <div v-if="$slots.actions" class="flex flex-items-center flex-wrap flex-gap-8 min-width-0">
      <slot name="actions" />
    </div>
  </div>
</template>
