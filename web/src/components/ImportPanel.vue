<script setup>
import { computed, ref } from 'vue'
import { api } from '../api.js'
import { toast } from '../state.js'
import { parseCSV } from '../format.js'
import SidePanel from './SidePanel.vue'

// Adding rows from a CSV file: read here in the browser, its columns
// matched to the table's by name or label, every row checked by the server
// first (nothing saved), then all saved at once, or none.
const props = defineProps({ table: { type: Object, required: true } })
const emit = defineEmits(['imported'])
const panel = ref(null)
const fileName = ref('')
const header = ref([])
const lines = ref([])
const checked = ref(null) // the last check's answer
const busy = ref(false)
const failure = ref('')

defineExpose({
  open() {
    fileName.value = ''
    header.value = []
    lines.value = []
    checked.value = null
    failure.value = ''
    panel.value.open()
  },
})

// What a file's column fills: a column people may set, found by its name or
// its label, ignoring case. The rest (the key, timestamps, "x (name)"
// columns of an export) is left out.
const settable = computed(() => props.table.columns.filter((c) => !c.readonly && !c.auto && c.widget !== 'file'))
const matched = computed(() =>
  header.value.map((h) => {
    const k = h.trim().toLowerCase()
    return settable.value.find((c) => c.name.toLowerCase() === k || c.label.toLowerCase() === k) || null
  }),
)
const used = computed(() => matched.value.filter(Boolean))
const ignored = computed(() => header.value.filter((_, i) => !matched.value[i]))
const missingRequired = computed(() => settable.value.filter((c) => c.required && !used.value.includes(c)))

// The rows as the API takes them: empty cells are no value, except text in
// a column that must have one.
const rows = computed(() =>
  lines.value.map((cells) => {
    const r = {}
    matched.value.forEach((c, i) => {
      if (!c) return
      const v = cells[i] ?? ''
      r[c.name] = v === '' && (c.nullable || !['string', 'text'].includes(c.type)) ? null : v
    })
    return r
  }),
)

async function pick(e) {
  const f = e.target.files?.[0]
  e.target.value = ''
  checked.value = null
  failure.value = ''
  missing.value = ''
  if (!f) return
  const all = parseCSV(await f.text())
  fileName.value = f.name
  header.value = all[0] || []
  lines.value = all.slice(1)
}

const label = (name) => props.table.columns.find((c) => c.name === name)?.label || name
const errorWords = (e) => (e.message ? e.message : Object.entries(e.fields || {}).map(([k, v]) => `${label(k)} ${v}`).join('; '))

// What stops a check or an import, in words, shown under the file picker
// once a button is pressed too early.
const missing = ref('')
const notReady = () => (!lines.value.length ? 'Pick a CSV file first.' : !used.value.length ? "None of the file's columns match this table's: name them as in the table." : '')
async function send(check) {
  missing.value = notReady()
  if (missing.value) return
  busy.value = true
  failure.value = ''
  try {
    const res = await api.importRows(props.table.name, rows.value, check)
    if (check) {
      checked.value = res
    } else if (res.errors.length) {
      checked.value = res
    } else {
      toast(`Added ${res.rows.toLocaleString()} ${res.rows === 1 ? 'row' : 'rows'} to ${props.table.label}.`, 'done')
      panel.value.close()
      emit('imported')
    }
  } catch (err) {
    failure.value = err.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <SidePanel ref="panel" :title="`Import into ${table.label}`" @submit="send(false)">
    <p class="text-body-2 text-secondary">
      A CSV file with a header row, columns named as in the table (the name or the label). Every row is checked before any is saved; then all are saved, or none.
    </p>
    <label class="button bg-raised border-subtle text-primary hover-bg-surface padding-x-16 cursor-pointer" style="align-self: flex-start">
      {{ fileName ? 'Pick another file' : 'Pick a CSV file' }}
      <input type="file" accept=".csv,text/csv" hidden @change="pick">
    </label>
    <span v-if="missing" class="error-message">{{ missing }}</span>

    <template v-if="fileName">
      <div class="text-body-2">
        <div class="font-weight-600 text-primary margin-bottom-4">{{ fileName }}: {{ lines.length.toLocaleString() }} {{ lines.length === 1 ? 'row' : 'rows' }}</div>
        <div class="text-secondary">Fills: {{ used.map((c) => c.label).join(', ') || 'nothing' }}</div>
        <div v-if="ignored.length" class="text-muted">Left out: {{ ignored.join(', ') }}</div>
        <div v-if="missingRequired.length" class="text-red-dark-1">Missing, and required: {{ missingRequired.map((c) => c.label).join(', ') }}</div>
      </div>

      <div v-if="lines.length && used.length" class="overflow-x-auto border border-subtle rounded-8">
        <table class="table table-compact text-body-3">
          <thead><tr><th v-for="c in used" :key="c.name" class="text-left text-nowrap text-muted font-weight-500">{{ c.label }}</th></tr></thead>
          <tbody>
            <tr v-for="(r, i) in rows.slice(0, 5)" :key="i"><td v-for="c in used" :key="c.name" class="text-nowrap">{{ r[c.name] ?? '—' }}</td></tr>
          </tbody>
        </table>
      </div>
      <p v-if="lines.length > 5" class="text-body-3 text-muted">The first 5 rows of {{ lines.length.toLocaleString() }}.</p>

      <div v-if="failure" class="bg-red-light-1 text-red-dark-1 rounded-8 padding-x-12 padding-y-8 text-body-2">{{ failure }}</div>
      <div v-else-if="checked && checked.errors.length" class="bg-red-light-1 text-red-dark-1 rounded-8 padding-x-12 padding-y-8 text-body-2">
        <div class="font-weight-600 margin-bottom-4">Nothing was saved. Fix these rows in the file, then pick it again:</div>
        <div v-for="e in checked.errors" :key="e.row">Row {{ e.row }}: {{ errorWords(e) }}</div>
      </div>
      <div v-else-if="checked" class="bg-primary-light-1 text-primary-dark-1 rounded-8 padding-x-12 padding-y-8 text-body-2">
        All {{ checked.rows.toLocaleString() }} rows look right. Nothing is saved until you import them.
      </div>
    </template>

    <template #actions>
      <button type="button" class="button grow-1 bg-raised border-subtle text-primary hover-bg-surface" :disabled="busy" @click="send(true)">Check</button>
      <button type="submit" class="button grow-1 bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600" :disabled="busy">
        Import {{ lines.length ? lines.length.toLocaleString() + ' rows' : '' }}
      </button>
    </template>
  </SidePanel>
</template>
