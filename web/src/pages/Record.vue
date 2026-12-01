<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { useRoute, useRouter, onBeforeRouteLeave } from 'vue-router'
import { api } from '../api.js'
import { table, toast, rememberLabel } from '../state.js'
import FieldInput from '../components/FieldInput.vue'
import RelatedList from '../components/RelatedList.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import Icon from '../components/Icon.vue'
import PageHeader from '../components/PageHeader.vue'
import NotFound from './NotFound.vue'
import CellValue from '../components/CellValue.vue'
import { fieldGroups, systemColumn } from '../meaning.js'

// One record: a form to create it (id null) or to change it, and below it
// the lists of rows in other tables that point to it.
const props = defineProps({ table: String, id: String })
const route = useRoute()
const router = useRouter()
const t = computed(() => table(props.table))
const creating = computed(() => props.id === null)

const row = ref(null)
const form = reactive({})
const original = ref({})
const errors = ref({})
const loadError = ref('')
const missing = ref(false)
const saving = ref(false)

// On a new record, readonly columns (auto ids, timestamps) have nothing to show.
const fields = computed(() => t.value.columns.filter((c) => !(creating.value && c.readonly)))
// The row's key, timestamps, counters and bookkeeping flags sit apart, in a
// System section, read-only: facts about the row, not things to edit.
const mainFields = computed(() => fields.value.filter((c) => creating.value || !systemColumn(t.value, c)))
const systemFields = computed(() => (creating.value ? [] : fields.value.filter((c) => systemColumn(t.value, c))))
const systemOpen = ref(false)
const systemPeek = computed(() => systemFields.value.filter((c) => c.name === t.value.primary_key || c.auto).slice(0, 3))
const editable = computed(() => (creating.value ? t.value.permissions.create : t.value.permissions.update))

// Sections of the form, and what is still needed before it can be saved:
// shown in the bar that stays at the bottom of the screen, so nobody has to
// scroll back up to find the one empty required field.
const groups = computed(() => fieldGroups(mainFields.value))
const requiredFields = computed(() => (editable.value ? mainFields.value.filter((c) => c.required && !c.readonly) : []))
const isEmpty = (v) => v === null || v === undefined || v === ''
const missingRequired = computed(() => requiredFields.value.filter((c) => isEmpty(form[c.name])))
function focusField(name) {
  const el = document.getElementById('in-' + name)
  const box = el?.closest('[data-field]') || el
  box?.scrollIntoView({ behavior: 'smooth', block: 'center' })
  const target = el?.matches('input, select, textarea, button') ? el : el?.querySelector('input, select, textarea, button')
  target?.focus({ preventScroll: true })
}

// A new row whose key is text the database doesn't fill in (an id column
// without a default): offer to make one instead of asking for a UUID.
const canGenerate = (c) => creating.value && c.name === t.value.primary_key && c.type === 'string' && !c.readonly && typeof crypto !== 'undefined' && !!crypto.randomUUID
function generate(c) {
  form[c.name] = crypto.randomUUID()
}

// Ctrl/Cmd+Enter saves from anywhere in the form.
function onKey(e) {
  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter' && editable.value && !saving.value) {
    e.preventDefault()
    save()
  }
}
const title = computed(() => {
  if (creating.value) return 'New ' + singular(t.value.label)
  // A row's name, when it has one; otherwise its kind and key ("Order 12"),
  // never the bare key, which the form shows anyway.
  const v = t.value.display !== t.value.primary_key ? row.value?.values[t.value.display] : null
  return v !== null && v !== undefined && v !== '' ? String(v) : `${singular(t.value.label)} ${props.id}`
})

function singular(label) {
  return label.endsWith('ies') ? label.slice(0, -3) + 'y' : label.endsWith('s') && !label.endsWith('ss') ? label.slice(0, -1) : label
}

function fill(values) {
  for (const k of Object.keys(form)) delete form[k]
  for (const c of fields.value) form[c.name] = values[c.name] ?? (c.type === 'bool' && creating.value ? false : null)
  original.value = JSON.parse(JSON.stringify(form))
}

async function load() {
  errors.value = {}
  if (!t.value) return
  if (creating.value) {
    let prefill = {}
    try {
      prefill = JSON.parse(route.query.prefill || '{}')
    } catch {}
    fill(prefill)
    return
  }
  try {
    row.value = await api.get(t.value.name, props.id)
    loadCounts()
    for (const [col, label] of Object.entries(row.value.labels || {})) rememberLabel(t.value.name, col, row.value.values[col], label)
    fill(row.value.values)
    loadError.value = ''
  } catch (e) {
    missing.value = e.status === 404
    loadError.value = missing.value ? '' : e.message
  }
}
watch(() => [props.table, props.id], load, { immediate: true })

const changed = computed(() => Object.keys(form).filter((k) => JSON.stringify(form[k]) !== JSON.stringify(original.value[k])))

async function save() {
  saving.value = true
  errors.value = {}
  try {
    if (creating.value) {
      const data = {}
      for (const [k, v] of Object.entries(form)) if (v !== null && v !== '') data[k] = v
      const saved = await api.create(t.value.name, data)
      original.value = JSON.parse(JSON.stringify(form)) // nothing unsaved any more
      toast(`${singular(t.value.label)} created.`)
      if (t.value.primary_key && saved.id !== undefined && saved.id !== null) router.replace(`/t/${t.value.name}/r/${encodeURIComponent(saved.id)}`)
      else router.push(`/t/${t.value.name}`)
    } else {
      if (!changed.value.length) {
        toast('Nothing has changed.')
        return
      }
      const data = {}
      for (const k of changed.value) data[k] = form[k]
      row.value = await api.update(t.value.name, props.id, data)
      for (const [col, label] of Object.entries(row.value.labels || {})) rememberLabel(t.value.name, col, row.value.values[col], label)
      const newId = row.value.id
      fill(row.value.values)
      toast('Saved.')
      if (newId !== undefined && String(newId) !== props.id) router.replace(`/t/${t.value.name}/r/${encodeURIComponent(newId)}`)
    }
  } catch (e) {
    errors.value = e.fields || {}
    const fieldNames = Object.keys(errors.value)
    if (!fieldNames.length || fieldNames.some((f) => !fields.value.some((c) => c.name === f))) toast(e.message, 'error')
  } finally {
    saving.value = false
  }
}

// A table many others point to can have dozens of tabs: each loads its rows
// the first time it is opened, not all at once with the page.
const openTab = ref(0)
const seenTabs = ref(new Set([0]))
watch(openTab, (i) => (seenTabs.value = new Set([...seenTabs.value, i])))
watch(() => props.id, () => {
  openTab.value = 0
  seenTabs.value = new Set([0])
})

// How many rows of each related table point here: on the tabs, in a line
// under the title, and in what Delete says it touches.
const counts = ref({})
async function loadCounts() {
  counts.value = {}
  if (!t.value.related.length) return
  try {
    counts.value = (await api.relatedCounts(t.value.name, props.id)).counts
  } catch {
    // the tabs work without numbers
  }
}
const countOf = (r) => counts.value[r.table + '.' + r.via]
const linked = computed(() =>
  t.value.related
    .map((r, i) => ({ r, i, n: countOf(r) }))
    .filter((x) => x.n > 0),
)
const tabsEl = ref(null)
function jumpTo(i) {
  openTab.value = i
  tabsEl.value?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}
const linkedWords = () => linked.value.map((x) => `${x.n.toLocaleString()} ${x.n === 1 ? singular(x.r.label).toLowerCase() : x.r.label.toLowerCase()}`)

const confirm = ref(null)
async function remove() {
  if (!Object.keys(counts.value).length) await loadCounts()
  const words = linkedWords()
  const message = words.length
    ? `This removes it from ${t.value.label} for good. Rows that point to it: ${words.join(', ')}. The database decides whether they go with it or the delete is refused.`
    : `This removes it from ${t.value.label} for good. Nothing else points to it.`
  const ok = await confirm.value.ask(`Delete ${title.value}?`, message)
  if (!ok) return
  try {
    await api.remove(t.value.name, props.id)
    original.value = JSON.parse(JSON.stringify(form))
    toast(`${singular(t.value.label)} deleted.`)
    router.push(`/t/${t.value.name}`)
  } catch (e) {
    toast(e.message, 'error')
  }
}

onBeforeRouteLeave(() => {
  if (changed.value.length && !saving.value) return window.confirm('Leave without saving your changes?')
})
</script>

<template>
  <NotFound v-if="!t" title="Table not found" :detail="`There's no table called ${props.table} here, or the config hides it.`" />
  <NotFound
    v-else-if="missing"
    :title="`${singular(t.label)} not found`"
    :detail="`There's no ${singular(t.label).toLowerCase()} ${props.id}. It may have been deleted.`"
    :back="{ to: `/t/${t.name}`, label: `Back to ${t.label}` }"
  />
  <div v-else data-record style="max-width: 1320px">
    <router-link :to="`/t/${t.name}`" class="a a-color-reset inline-flex flex-items-center flex-gap-4 text-body-3 text-secondary hover-text-primary margin-bottom-8">
      <Icon name="back" :size="14" /> Back to {{ t.label }}
    </router-link>

    <div v-if="loadError" class="bg-red-light-1 text-red-dark-1 border border-subtle rounded-8 padding-x-16 padding-y-12 text-body-2">{{ loadError }}</div>

    <template v-else-if="creating || row">
      <PageHeader :title="title">
        <template v-if="!creating && linked.length">
          <template v-for="(x, k) in linked" :key="x.i">{{ k ? ' · ' : '' }}<button type="button" class="a a-color-reset text-primary-1 bg-transparent border-none padding-0 cursor-pointer text-body-3" @click="jumpTo(x.i)">{{ linkedWords()[k] }}</button></template>
        </template>
        <template #actions>
          <button v-if="!creating && t.permissions.delete" type="button" class="inline-flex flex-items-center flex-gap-4 bg-transparent border-none padding-0 cursor-pointer text-body-2 font-weight-600 text-red-dark-1 hover-text-primary" @click="remove">
            <Icon name="trash" :size="14" /> Delete
          </button>
        </template>
      </PageHeader>

      <form data-record-form @submit.prevent="save" @keydown="onKey">
        <fieldset v-for="g in groups" :key="g.key" data-group class="border-none margin-0 padding-0 margin-bottom-24">
          <legend v-if="groups.length > 1" class="flex flex-items-baseline flex-gap-8 padding-0 margin-bottom-12">
            <span class="text-body-2 font-weight-700 text-primary">{{ g.label }}</span>
            <span class="text-body-3 text-muted">{{ g.fields.length }} {{ g.fields.length === 1 ? 'field' : 'fields' }}<template v-if="g.fields.some((c) => c.required && !c.readonly && editable)"> · {{ g.fields.filter((c) => c.required && !c.readonly && !isEmpty(form[c.name])).length }}/{{ g.fields.filter((c) => c.required && !c.readonly).length }} required filled</template></span>
          </legend>
          <div data-fields :data-long="g.key === 'long' ? '' : null">
            <div v-for="c in g.fields" :key="c.name" data-field :data-missing="editable && c.required && !c.readonly && isEmpty(form[c.name]) ? '' : null">
              <div class="flex flex-items-center flex-justify-between flex-gap-8 margin-bottom-4">
                <label :for="'in-' + c.name" class="block text-body-3 font-weight-600 text-primary">
                  {{ c.label }}<span v-if="c.required && !c.readonly" class="text-red-dark-1" aria-hidden="true"> *</span><span v-if="c.required && !c.readonly" class="visually-hidden"> (required)</span>
                </label>
                <button v-if="canGenerate(c)" type="button" class="bg-transparent border-none padding-0 cursor-pointer text-body-3 font-weight-600 text-primary-1 hover-text-primary" @click="generate(c)">Generate</button>
              </div>
              <FieldInput :id="'in-' + c.name" :table="t.name" :column="editable ? c : { ...c, readonly: true }" v-model="form[c.name]" :error="errors[c.name]" />
            </div>
          </div>
        </fieldset>
        <details v-if="systemFields.length" class="margin-bottom-12 padding-top-8" @toggle="systemOpen = $event.target.open">
          <summary class="flex flex-items-center flex-wrap flex-gap-8 cursor-pointer text-body-3 text-muted padding-y-4">
            <Icon name="down" :size="14" class="rotate-when-open" />
            <span class="font-weight-600 text-secondary">System</span>
            <!-- The key facts while closed; open, they are right below. -->
            <span v-for="c in systemOpen ? [] : systemPeek" :key="c.name">· {{ c.label }} <CellValue :col="c" :value="form[c.name]" empty="not set" /></span>
          </summary>
          <div class="flex flex-wrap flex-gutter-12 padding-top-8">
            <div v-for="c in systemFields" :key="c.name" class="width-25 width-50-md width-100-xs margin-bottom-8">
              <div class="text-body-3 font-weight-600 text-muted margin-bottom-4">{{ c.label }}</div>
              <FieldInput :id="'in-' + c.name" :table="t.name" :column="{ ...c, readonly: true }" :model-value="form[c.name]" />
            </div>
          </div>
        </details>
        <div v-if="editable" data-actionbar class="flex flex-items-center flex-wrap flex-gap-12 border-top border-subtle padding-y-12 sticky bottom-0 z-2 bg-base">
          <span v-if="requiredFields.length" class="text-body-3 font-weight-600" :class="missingRequired.length ? 'text-secondary' : 'text-green-dark-1'" aria-live="polite">
            {{ missingRequired.length ? `Required: ${requiredFields.length - missingRequired.length} of ${requiredFields.length} filled` : 'All required fields filled' }}
          </span>
          <span v-if="missingRequired.length" class="flex flex-wrap flex-items-center flex-gap-4">
            <span class="text-body-3 text-muted">Still needed:</span>
            <button v-for="c in missingRequired" :key="c.name" type="button" class="cursor-pointer text-body-3 font-weight-600 padding-x-8 padding-y-2 rounded-8 border border-subtle bg-base text-primary hover-border-primary-1" @click="focusField(c.name)">{{ c.label }}</button>
          </span>
          <span v-if="!creating && changed.length" class="text-body-3 text-muted">{{ changed.length }} unsaved {{ changed.length === 1 ? 'change' : 'changes' }}</span>
          <span class="flex flex-items-center flex-gap-16 margin-left-auto">
            <span class="text-body-3 text-muted hidden-md">Ctrl/⌘ + Enter</span>
            <router-link :to="`/t/${t.name}`" class="a a-color-reset text-body-2 font-weight-600 text-secondary hover-text-primary">Cancel</router-link>
            <button type="submit" class="button button-sm bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600 padding-x-20" :disabled="saving">
              {{ saving ? 'Saving...' : creating ? 'Create' : 'Save' }}
            </button>
          </span>
        </div>
      </form>

      <section v-if="!creating && t.related.length" ref="tabsEl" class="margin-top-24">
        <div class="tabs">
          <div class="flex flex-gap-24 border-bottom border-subtle overflow-x-auto">
            <label v-for="(r, i) in t.related" :key="r.table + r.via" class="tab padding-y-8 text-body-2 font-weight-600 text-nowrap">
              <input type="radio" name="related" :checked="i === openTab" @change="openTab = i">{{ r.label }}<span v-if="countOf(r) !== undefined" class="text-muted font-weight-500 margin-left-4">{{ countOf(r).toLocaleString() }}</span>
            </label>
          </div>
          <div v-for="r in t.related" :key="'p-' + r.table + r.via" class="panel padding-y-16">
            <RelatedList v-if="seenTabs.has(t.related.indexOf(r))" :related="r" :parent-id="row.id" />
          </div>
        </div>
      </section>
    </template>
    <p v-else class="text-body-2 text-muted">Loading...</p>

    <ConfirmDialog ref="confirm" />
  </div>
</template>
