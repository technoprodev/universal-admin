<script setup>
import { computed } from 'vue'
import { state } from '../state.js'
import { optionLabel, shortText, polyTable, singular } from '../format.js'
import { imageURL, bgImage } from '../meaning.js'
import Icon from './Icon.vue'
import TimeValue from './TimeValue.vue'
import { withFrom } from '../back.js'

// One value in a list cell, or a read-only field. col is a model column (or
// a view column with the same fields); label is the relation's display
// text, when there is one; full shows long text whole; empty is what
// nothing reads as; row is the row's values, for a polymorphic *_id.
const props = defineProps({ col: Object, value: null, label: String, link: Boolean, full: Boolean, empty: { type: String, default: '—' }, row: Object })
// A polymorphic *_id: its *_type in the same row names the table, so it
// reads "Review #10" and opens that row.
const target = computed(() => (props.col.polymorphic && props.row ? polyTable(props.row[props.col.polymorphic], state.schema?.tables || []) : null))
</script>

<template>
  <span v-if="value === null || value === undefined" class="text-muted">{{ empty }}</span>
  <template v-else-if="target">
    <router-link v-if="link" :to="withFrom(`/t/${target.name}/r/${encodeURIComponent(value)}`, $route?.fullPath)" class="a text-primary-1" @click.stop>{{ singular(target.label) }} #{{ value }}</router-link>
    <span v-else>{{ singular(target.label) }} #{{ value }}</span>
  </template>
  <template v-else-if="col.type === 'relation'">
    <router-link v-if="link && col.relation" :to="withFrom(`/t/${col.relation.table}/r/${encodeURIComponent(value)}`, $route?.fullPath)" class="a text-primary-1" @click.stop>{{ label ?? value }}</router-link>
    <span v-else>{{ label ?? value }}</span>
  </template>
  <span v-else-if="col.type === 'bool'" class="inline-flex flex-items-center flex-gap-4" :class="value ? 'text-green-dark-1' : 'text-muted'">
    <Icon v-if="value" name="check" :size="14" />{{ value ? 'Yes' : 'No' }}
  </span>
  <span v-else-if="col.type === 'enum'" class="inline-flex flex-items-center text-nowrap height-24px padding-x-8 rounded-4 text-body-3 font-weight-500 bg-sunken text-secondary">{{ optionLabel(col, value) }}</span>
  <TimeValue v-else-if="['date', 'datetime', 'time'].includes(col.type)" :value="String(value)" :type="col.type" />
  <span v-else-if="!full && imageURL(col, value)" class="inline-flex flex-items-center flex-gap-8 min-width-0">
    <span class="has-bg-img size-24px rounded-4 shrink-0"><span class="bg-img" :style="bgImage(value)"></span></span><span class="text-ellipsis">{{ shortText(value, 40) }}</span>
  </span>
  <span v-else-if="col.type === 'text' || col.type === 'json'">{{ full ? value : shortText(value) }}</span>
  <span v-else>{{ value }}</span>
</template>
