<script setup>
import PageHeader from '../components/PageHeader.vue'
import Icon from '../components/Icon.vue'

// Whatever isn't there: an address the app doesn't have, a table or view
// the config hides, or a row that was deleted. back is where to go instead.
defineProps({
  title: { type: String, default: 'Page not found' },
  detail: { type: String, default: "This address doesn't lead anywhere in this admin." },
  back: { type: Object, default: () => ({ to: '/', label: 'Go to the start' }) },
})
</script>

<template>
  <div data-not-found style="max-width: 560px">
    <PageHeader :title="title">{{ detail }}</PageHeader>
    <router-link :to="back.to" class="a a-color-reset inline-flex flex-items-center flex-gap-4 text-body-2 font-weight-600 text-primary-1">
      <Icon name="back" :size="16" /> {{ back.label }}
    </router-link>
  </div>
</template>
