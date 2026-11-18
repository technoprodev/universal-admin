<template>
  <div class="form-page">
    <div class="form-header">
      <router-link :to="`/table/${tableName}`" class="back-link">← Back to {{ tableDef.label || tableName }}</router-link>
      <h2>{{ isEdit ? 'Edit' : 'New' }} {{ tableDef.label || tableName }}</h2>
    </div>

    <div v-if="loadError" class="error-box">{{ loadError }}</div>
    <div v-if="loading"   class="loading-msg">Loading…</div>

    <form v-if="!loading && !loadError" @submit.prevent="submit" class="form-card">
      <div
        v-for="[colName, colDef] in writableCols"
        :key="colName"
        class="field"
      >
        <label :for="colName">
          {{ colDef.label || colName }}
          <span v-if="colDef.required" class="required" title="Required">*</span>
        </label>

        <textarea
          v-if="colDef.type === 'text'"
          :id="colName"
          v-model="formData[colName]"
          :required="colDef.required"
          rows="4"
        />

        <input
          v-else-if="colDef.type === 'string'"
          :id="colName"
          type="text"
          v-model="formData[colName]"
          :required="colDef.required"
        />

        <input
          v-else-if="colDef.type === 'int'"
          :id="colName"
          type="number"
          v-model.number="formData[colName]"
          :required="colDef.required"
        />

        <input
          v-else-if="colDef.type === 'date'"
          :id="colName"
          type="date"
          v-model="formData[colName]"
          :required="colDef.required"
        />

        <label v-else-if="colDef.type === 'bool'" class="bool-toggle">
          <input :id="colName" type="checkbox" v-model="formData[colName]" />
          <span>{{ formData[colName] ? 'Yes' : 'No' }}</span>
        </label>

        <select
          v-else-if="colDef.type === 'enum' || colDef.type === 'small_fk'"
          :id="colName"
          v-model="formData[colName]"
          :required="colDef.required"
        >
          <option value="">— Select —</option>
          <option v-for="opt in colDef.options" :key="opt.value" :value="opt.value">
            {{ opt.label }}
          </option>
        </select>

        <LargeFkInput
          v-else-if="colDef.type === 'large_fk'"
          :colDef="colDef"
          :tableName="tableName"
          :initialLabel="largeFkLabels[colName] ?? ''"
          v-model="formData[colName]"
        />

        <input
          v-else
          :id="colName"
          type="text"
          v-model="formData[colName]"
        />
      </div>

      <div v-if="submitError" class="error-box">{{ submitError }}</div>

      <div class="form-actions">
        <button type="submit" :disabled="submitting" class="btn btn-primary">
          {{ submitting ? 'Saving…' : 'Save' }}
        </button>
        <router-link :to="`/table/${tableName}`" class="btn btn-secondary">Cancel</router-link>
      </div>
    </form>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { call } from '../api.js'
import LargeFkInput from './LargeFkInput.vue'

const props = defineProps({ schema: Object })
const route  = useRoute()
const router = useRouter()

const tableName = computed(() => route.params.name)
const recordId  = computed(() => route.params.id ?? null)
const isEdit    = computed(() => !!recordId.value)
const tableDef  = computed(() => props.schema?.[tableName.value] ?? {})
const columns   = computed(() => tableDef.value.columns ?? {})

// Only writable columns (not readonly)
const writableCols = computed(() =>
  Object.entries(columns.value).filter(([, def]) => !def.readonly)
)

// ── State ──────────────────────────────────────────────────────────────────
const formData     = ref({})
const largeFkLabels = ref({})  // stores the display labels for large_fk fields in edit mode
const loading      = ref(false)
const loadError    = ref(null)
const submitting   = ref(false)
const submitError  = ref(null)

// ── Init form ──────────────────────────────────────────────────────────────
function initForm() {
  const data = {}
  for (const [name, def] of writableCols.value) {
    if (def.type === 'bool') data[name] = false
    else data[name] = ''
  }
  formData.value = data
}

onMounted(async () => {
  initForm()
  if (!isEdit.value) return

  loading.value = true
  loadError.value = null
  try {
    const res = await call('detail', { table: tableName.value, id: recordId.value })
    const row = res.data

    for (const [name, def] of writableCols.value) {
      if (def.type === 'large_fk') {
        // detail returns the display label; store it as the label hint,
        // leave the ID as null so it's excluded from patch unless re-selected
        largeFkLabels.value[name] = row[name] ?? ''
        formData.value[name] = null
      } else if (def.type === 'bool') {
        formData.value[name] = row[name] == 1 || row[name] === true
      } else {
        formData.value[name] = row[name] ?? ''
      }
    }
  } catch (e) {
    loadError.value = e.message
  } finally {
    loading.value = false
  }
})

// ── Submit ─────────────────────────────────────────────────────────────────
async function submit() {
  submitError.value = null
  submitting.value  = true
  try {
    const data = buildPayload()

    if (isEdit.value) {
      await call('update', { table: tableName.value, id: recordId.value, data })
    } else {
      await call('create', { table: tableName.value, data })
    }
    router.push(`/table/${tableName.value}`)
  } catch (e) {
    submitError.value = e.message
  } finally {
    submitting.value = false
  }
}

function buildPayload() {
  const data = {}
  for (const [name, def] of writableCols.value) {
    const val = formData.value[name]
    // In edit mode, skip large_fk fields that were not re-selected (still null)
    if (isEdit.value && def.type === 'large_fk' && val === null) continue
    // Skip empty strings for non-required fields on update
    if (isEdit.value && (val === '' || val === null)) continue
    data[name] = val
  }
  return data
}
</script>

<style scoped>
.form-page { max-width: 640px; }

.form-header { margin-bottom: 20px; }
.back-link { font-size: 13px; color: #6b7280; text-decoration: none; display: block; margin-bottom: 6px; }
.back-link:hover { color: #374151; }
h2 { font-size: 20px; font-weight: 600; }

.loading-msg { color: #9ca3af; padding: 20px 0; }

.form-card {
  background: #fff;
  border: 1px solid #e5e7eb;
  border-radius: 10px;
  padding: 24px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.field { display: flex; flex-direction: column; gap: 5px; }

.field label {
  font-size: 13px;
  font-weight: 600;
  color: #374151;
}

.field input[type="text"],
.field input[type="number"],
.field input[type="date"],
.field select,
.field textarea {
  padding: 8px 10px;
  border: 1px solid #d1d5db;
  border-radius: 6px;
  font-size: 14px;
  font-family: inherit;
  width: 100%;
}
.field input:focus,
.field select:focus,
.field textarea:focus {
  outline: none;
  border-color: #3b82f6;
  box-shadow: 0 0 0 3px rgba(59,130,246,.15);
}

.bool-toggle { display: flex; align-items: center; gap: 8px; font-weight: 400; }
.bool-toggle input { width: auto; }

.required { color: #ef4444; margin-left: 2px; }

.form-actions { display: flex; gap: 10px; padding-top: 4px; }
</style>
