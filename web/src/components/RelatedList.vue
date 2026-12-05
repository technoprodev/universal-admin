<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '../api.js'
import { table, column } from '../state.js'
import DataTable from './DataTable.vue'
import Pager from './Pager.vue'
import Icon from './Icon.vue'
import { inlineEditable, saveCell, whyNotInline } from '../inline.js'
import { withFrom } from '../back.js'

// The rows of another table that point at this record: a customer's orders.
// expected: how many rows the tab's count says there are, so the loading
// state already has the right shape and nothing jumps when they arrive.
const props = defineProps({ related: Object, parentId: null, expected: Number })
const PER_PAGE = 10

const child = computed(() => table(props.related.table))
const columns = computed(() => child.value.list_columns.filter((n) => n !== props.related.via).map((n) => ({ key: n, ...column(child.value, n) })))
const result = ref(null)
const error = ref('')
const page = ref(1)

async function load() {
  try {
    result.value = await api.list(child.value.name, { page: page.value, per_page: PER_PAGE, parent: { column: props.related.via, value: props.parentId } })
    error.value = ''
  } catch (e) {
    error.value = e.message
  }
}
watch(page, load, { immediate: true })

const prefill = computed(() => encodeURIComponent(JSON.stringify({ [props.related.via]: props.parentId })))
const allLink = computed(() => withFrom(`/t/${child.value.name}?f=${encodeURIComponent(JSON.stringify({ [props.related.via]: [props.parentId] }))}`, route.fullPath))
// Cells change in place here too, as in the table's own list.
const canEditCell = (c) => inlineEditable(child.value, c)
const saveOne = (row, key, value) => saveCell(child.value, result.value.rows, row, key, value)
// A row opened from here remembers this record and tab (from=), so its back
// link and a delete there come back to this tab.
const route = useRoute()
const rowLink = (row) => (child.value.primary_key ? withFrom(`/t/${child.value.name}/r/${encodeURIComponent(row.id)}`, route.fullPath) : null)
const addLink = computed(() => withFrom(`/t/${child.value.name}/new?prefill=${prefill.value}`, route.fullPath))
</script>

<template>
  <div>
    <p v-if="error" class="text-body-2 text-red-dark-1">{{ error }}</p>
    <template v-else-if="!result">
      <p v-if="expected === 0" class="skeleton text-body-2 padding-y-8" aria-busy="true" inert><span>No {{ related.label.toLowerCase() }} yet. Add one</span></p>
      <div v-else aria-busy="true" inert>
        <div class="skeleton flex flex-items-center flex-gap-12 margin-bottom-8">
          <span class="grow-1 text-body-3"><span>00 rows</span></span>
          <span v-if="child.permissions.create" class="button button-sm padding-x-12">Add</span>
        </div>
        <div class="overflow-hidden bg-raised border border-subtle rounded-8">
          <table class="table table-compact text-body-2">
            <thead>
              <tr><th v-for="c in columns" :key="c.key" class="text-nowrap text-body-3 font-weight-500 text-muted text-left">{{ c.label }}</th></tr>
            </thead>
            <tbody class="skeleton">
              <tr v-for="i in Math.min(expected ?? 3, PER_PAGE)" :key="i"><td v-for="(c, j) in columns" :key="c.key" class="text-nowrap"><span>{{ ['Placeholder', 'Longer text', 'Short'][(i + j) % 3] }}</span></td></tr>
            </tbody>
          </table>
        </div>
      </div>
    </template>
    <!-- Nothing yet: one quiet line, not an empty table. -->
    <p v-else-if="result && !result.total" class="text-body-2 text-secondary padding-y-8">
      No {{ related.label.toLowerCase() }} yet.
      <router-link v-if="child.permissions.create" :to="addLink" class="a text-primary-1 font-weight-600">Add one</router-link>
    </p>
    <template v-else-if="result">
      <div class="flex flex-items-center flex-gap-12 margin-bottom-8">
        <span class="grow-1 text-body-3 text-muted">{{ result.total.toLocaleString() + (result.total === 1 ? ' row' : ' rows') }}</span>
        <router-link v-if="result.total > PER_PAGE && column(child, related.via)?.filter === 'in'" :to="allLink" class="a text-body-3">Open as a list</router-link>
        <router-link v-if="child.permissions.create" :to="addLink" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface flex flex-items-center flex-gap-4 padding-x-12">
          <Icon name="plus" :size="16" /> Add
        </router-link>
      </div>
      <DataTable :columns="columns" :rows="result.rows" :sortable="false" :row-link="rowLink" :primary-key="child.primary_key" :display="child.display" :label="related.label" :table="child.name" :editable="canEditCell" :why-not="(c) => whyNotInline(child, c)" :save-cell="saveOne">
        <template #empty><div class="padding-24 text-center text-body-2 text-secondary">None yet.</div></template>
      </DataTable>
      <Pager v-if="result.total > PER_PAGE" :page="result.page" :per-page="result.per_page" :total="result.total" @page="page = $event" />
    </template>
  </div>
</template>
