<script setup>
import { computed } from 'vue'
import { formatDate, formatTime, formatDateTime, relativeTime, exactTime } from '../time.js'

// A date, time or datetime, the same way everywhere. A datetime is shown in
// the viewer's own time ("3 hours ago" when recent) with the exact UTC time
// and the zone on hover.
const props = defineProps({ value: String, type: String })
const text = computed(() => {
  if (props.type === 'date') return formatDate(props.value)
  if (props.type === 'time') return formatTime(props.value)
  return relativeTime(props.value) ?? formatDateTime(props.value)
})
const hover = computed(() => (props.type === 'datetime' ? exactTime(props.value) : null))
</script>

<template>
  <time :datetime="value" :title="hover" class="text-nowrap" :style="hover ? 'text-decoration: underline dotted; text-underline-offset: 3px; text-decoration-color: var(--color-border-subtle, currentColor)' : null">{{ text }}</time>
</template>
