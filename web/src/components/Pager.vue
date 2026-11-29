<script setup>
import { computed } from 'vue'
import Icon from './Icon.vue'

const props = defineProps({ page: Number, perPage: Number, total: Number })
const emit = defineEmits(['page'])
const pages = computed(() => Math.max(1, Math.ceil(props.total / props.perPage)))
const from = computed(() => (props.total ? (props.page - 1) * props.perPage + 1 : 0))
const to = computed(() => Math.min(props.total, props.page * props.perPage))
</script>

<template>
  <div class="flex flex-items-center flex-justify-between flex-gap-12 margin-top-12 text-body-3 text-secondary">
    <span>{{ from.toLocaleString() }}–{{ to.toLocaleString() }} of {{ total.toLocaleString() }}</span>
    <div v-if="pages > 1" class="flex flex-items-center flex-gap-8">
      <button type="button" class="button button-sm bg-raised border-subtle text-primary padding-x-8" :disabled="page <= 1" aria-label="Previous page" @click="emit('page', page - 1)">
        <Icon name="left" :size="16" />
      </button>
      <span>Page {{ page }} of {{ pages.toLocaleString() }}</span>
      <button type="button" class="button button-sm bg-raised border-subtle text-primary padding-x-8" :disabled="page >= pages" aria-label="Next page" @click="emit('page', page + 1)">
        <Icon name="right" :size="16" />
      </button>
    </div>
  </div>
</template>
