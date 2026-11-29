<script setup>
import { state } from '../state.js'
import PageHeader from '../components/PageHeader.vue'
</script>

<template>
  <div style="max-width: 960px">
    <PageHeader :title="state.session.picks && state.session.database ? state.session.database.label : state.session.app_name">
      {{ state.schema.tables.length }} tables<template v-if="state.schema.views.length">, {{ state.schema.views.length }} views</template>. Pick one to start.
    </PageHeader>
    <div class="flex flex-wrap flex-gutter-12">
      <div v-for="v in state.schema.views" :key="'v-' + v.name" class="width-1-3 width-50-md width-100-xs">
        <router-link :to="`/v/${v.name}`" class="a a-color-reset block bg-raised border border-subtle rounded-8 padding-16 hover-bg-surface margin-bottom-12">
          <span class="block font-weight-600 text-primary">{{ v.label }}</span>
          <span class="block text-body-3 text-muted">{{ v.group_by ? `${v.table} by ${v.group_by.label.toLowerCase()}` : `View of ${v.table}` }}</span>
        </router-link>
      </div>
      <div v-for="t in state.schema.tables" :key="t.name" class="width-1-3 width-50-md width-100-xs">
        <router-link :to="`/t/${t.name}`" class="a a-color-reset block bg-raised border border-subtle rounded-8 padding-16 hover-bg-surface margin-bottom-12">
          <span class="block font-weight-600 text-primary">{{ t.label }}</span>
          <span class="block text-body-3 text-muted">{{ t.columns.length }} columns<template v-if="t.related.length"> · linked to {{ t.related.length }}</template></span>
        </router-link>
      </div>
    </div>
    <p v-if="!state.schema.tables.length" class="text-body-2 text-secondary">The database has no tables yet, or the config hides them all.</p>
  </div>
</template>
