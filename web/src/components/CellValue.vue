<script setup>
import { optionLabel, shortText } from '../format.js'

// One value in a list cell. col is a model column (or a view column with
// the same fields); label is the relation's display text, when there is one.
const props = defineProps({ col: Object, value: null, label: String, link: Boolean })
</script>

<template>
  <span v-if="value === null || value === undefined" class="text-muted">—</span>
  <template v-else-if="col.type === 'relation'">
    <router-link v-if="link && col.relation" :to="`/t/${col.relation.table}/r/${encodeURIComponent(value)}`" class="a" @click.stop>{{ label ?? value }}</router-link>
    <span v-else>{{ label ?? value }}</span>
  </template>
  <span
    v-else-if="col.type === 'bool'"
    class="inline-flex flex-items-center flex-justify-center text-nowrap height-24px padding-x-8 rounded-8 text-body-3 font-weight-500"
    :class="value ? 'bg-green-light-1 text-green-dark-2' : 'bg-sunken text-secondary'"
  >{{ value ? 'Yes' : 'No' }}</span>
  <span
    v-else-if="col.type === 'enum'"
    class="inline-flex flex-items-center flex-justify-center text-nowrap height-24px padding-x-8 rounded-8 text-body-3 font-weight-500 bg-sunken text-primary border border-subtle"
  >{{ optionLabel(col, value) }}</span>
  <span v-else-if="col.type === 'text' || col.type === 'json'">{{ shortText(value) }}</span>
  <span v-else>{{ value }}</span>
</template>
