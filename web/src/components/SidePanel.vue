<script setup>
import { ref } from 'vue'
import Icon from './Icon.vue'

// A panel from the right on a wide screen, the whole screen on a phone:
// title and close pinned on top, actions pinned at the bottom, the content
// scrolling between. open() and close() from the parent.
defineProps({ title: String })
const emit = defineEmits(['submit'])
const el = ref(null)
defineExpose({ open: () => el.value.showModal(), close: () => el.value.open && el.value.close(), isOpen: () => !!el.value?.open })
</script>

<template>
  <dialog ref="el" data-panel closedby="any" class="dialog bg-raised border-left border-subtle shadow-3" :aria-label="title">
    <form @submit.prevent="emit('submit')">
      <div class="flex flex-items-center flex-justify-between flex-gap-12 padding-x-20 padding-y-12 border-bottom border-subtle">
        <div class="h6 font-weight-600 text-primary">{{ title }}</div>
        <button type="button" class="button button-sm bg-transparent border-transparent text-muted hover-text-primary padding-x-8" aria-label="Close" @click="el.close()">
          <Icon name="close" />
        </button>
      </div>
      <div data-panel-body class="flex flex-column flex-gap-16 padding-20">
        <slot />
      </div>
      <div class="flex flex-gap-8 padding-x-20 padding-y-12 border-top border-subtle">
        <slot name="actions" />
      </div>
    </form>
  </dialog>
</template>
