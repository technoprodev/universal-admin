<script setup>
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useRoute, useRouter, onBeforeRouteLeave } from 'vue-router'
import { api } from '../api.js'
import { state, table, toast, rememberLabel, recordTitles } from '../state.js'
import { withFrom, trail, keepTrail, backTo } from '../back.js'
import FieldInput from '../components/FieldInput.vue'
import FileField from '../components/FileField.vue'
import RelatedList from '../components/RelatedList.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import Icon from '../components/Icon.vue'
import { singular, polyTable } from '../format.js'
import PageHeader from '../components/PageHeader.vue'
import NotFound from './NotFound.vue'
import CellValue from '../components/CellValue.vue'
import { fieldWidth, systemColumn } from '../meaning.js'

// One record: a form to create it (id null) or to change it, and below it
// the lists of rows in other tables that point to it.
const props = defineProps({ table: String, id: String })
const route = useRoute()
const router = useRouter()
const t = computed(() => table(props.table))
const creating = computed(() => props.id === null)

// pointsAt is the table a polymorphic *_id's row is in, named by the
// *_type beside it, while the form holds both; null otherwise.
const pointsAt = (c) => (c.polymorphic && form[c.name] != null && form[c.name] !== '' ? polyTable(form[c.polymorphic], state.schema?.tables || []) : null)

const row = ref(null)
const form = reactive({})
const original = ref({})
const errors = ref({})
const loadError = ref('')
const missing = ref(false)
const saving = ref(false)
const copiedFrom = ref(null)
const copyNote = ref('') // what a copy left empty or must change, said under the title

// On a new record, readonly columns (auto ids, timestamps) have nothing to show.
const fields = computed(() => t.value.columns.filter((c) => !(creating.value && c.readonly)))
// The row's key, timestamps, counters and bookkeeping flags sit apart, in a
// System section, read-only: facts about the row, not things to edit.
const mainFields = computed(() => fields.value.filter((c) => creating.value || !systemColumn(t.value, c)))
const systemFields = computed(() => (creating.value ? [] : fields.value.filter((c) => systemColumn(t.value, c))))
const systemOpen = ref(false)
const systemPeek = computed(() => systemFields.value.filter((c) => c.name === t.value.primary_key || c.auto).slice(0, 3))
const editable = computed(() => (creating.value ? t.value.permissions.create : t.value.permissions.update))
// Where to go back to: the record this one was opened from (a parent's tab),
// or else its table's list. Only a path inside the admin is followed.
watch(
  () => [route.path, row.value && title.value],
  ([path, name]) => {
    if (name && !creating.value) recordTitles[path] = name
  },
)

const from = computed(() => trail(route.query))
const back = computed(() => backTo(from.value, props.table))

const title = computed(() => {
  if (creating.value) return 'New ' + singular(t.value.label)
  // A row's name, when it has one; a linking row's, from what it links
  // ("Kiki Santoso · Brand book 2026"); otherwise its kind and key
  // ("Order 12"), never the bare key, which the form shows anyway.
  const v = t.value.display !== t.value.primary_key ? row.value?.values[t.value.display] : null
  if (v !== null && v !== undefined && v !== '') return String(v)
  const links = (t.value.name_from || []).map((n) => row.value?.labels?.[n]).filter((l) => l)
  return links.length ? links.join(' · ') : `${singular(t.value.label)} ${props.id}`
})

function fill(values) {
  for (const k of Object.keys(form)) delete form[k]
  for (const c of fields.value) form[c.name] = values[c.name] ?? (c.type === 'bool' && creating.value ? false : null)
  original.value = JSON.parse(JSON.stringify(form))
}

const andList = (w) => (w.length < 2 ? w.join('') : w.slice(0, -1).join(', ') + ' and ' + w[w.length - 1])

// copyNoteFor says what a copy did: the unique fields it left empty, the
// sets of columns that must not all stay the same, or that nothing could be
// copied at all (every field is unique), when the form would look new.
function copyNoteFor(emptied, copied) {
  if (!copied && emptied.length) return 'Nothing could be copied: every field must be unique.'
  const label = (name) => t.value.columns.find((c) => c.name === name)?.label || name
  const notes = []
  if (emptied.length) notes.push(`${andList(emptied)} ${emptied.length > 1 ? 'start' : 'starts'} empty: no two rows can share ${emptied.length > 1 ? 'them' : 'it'}.`)
  const sets = (t.value.unique_together || []).map((set) => `No two rows can have the same ${andList(set.map(label))}: change at least one, then create it.`)
  return [...notes, ...(sets.length ? sets : ['Change what differs, then create it.'])].join(' ')
}

async function load() {
  errors.value = {}
  if (!t.value) return
  if (creating.value) {
    let prefill = {}
    try {
      prefill = JSON.parse(route.query.prefill || '{}')
    } catch {}
    // A copy of another row: its values, except the key, what the database
    // or the admin fills in (timestamps, counters), and unique values, which
    // start empty. Columns unique only together are kept: one of them
    // usually differs. The note under the title says what happened.
    copiedFrom.value = null
    copyNote.value = ''
    if (route.query.copy) {
      try {
        const src = await api.get(t.value.name, route.query.copy)
        // Its name, or its number the way search results show one (#12) when
        // the table has no name column.
        const name = t.value.display !== t.value.primary_key ? src.values[t.value.display] : null
        copiedFrom.value = name ?? '#' + route.query.copy
        const emptied = []
        let copied = 0
        for (const c of t.value.columns) {
          if (c.name === t.value.primary_key || c.readonly || c.auto) continue
          if (c.unique) emptied.push(c.label)
          else {
            prefill[c.name] = src.values[c.name]
            copied++
          }
        }
        copyNote.value = copyNoteFor(emptied, copied)
        for (const [col, label] of Object.entries(src.labels || {})) rememberLabel(t.value.name, col, src.values[col], label)
      } catch (e) {
        toast(e.message, 'error')
      }
    }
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

// What is still needed before the form can be saved, shown in the bar that
// stays at the bottom of the screen: on a long record nobody has to scroll
// back up to find the one empty required field. (From Jojo's PR #1.)
const requiredFields = computed(() => (editable.value ? mainFields.value.filter((c) => c.required && !c.readonly) : []))
const isBlank = (v) => v === null || v === undefined || v === ''
const missingRequired = computed(() => requiredFields.value.filter((c) => isBlank(form[c.name])))
function focusField(name) {
  const el = document.getElementById('in-' + name)
  const box = el?.closest('[data-field]') || el
  box?.scrollIntoView({ behavior: 'smooth', block: 'center' })
  const target = el?.matches('input, select, textarea, button') ? el : el?.querySelector('input, select, textarea, button')
  target?.focus({ preventScroll: true })
}

// A new row whose key is text the database doesn't fill in: offer to make
// one rather than ask for a UUID by hand.
const canGenerate = (c) => creating.value && c.name === t.value.primary_key && c.type === 'string' && !c.readonly && !!globalThis.crypto?.randomUUID
function generate(c) {
  form[c.name] = crypto.randomUUID()
}

// While the form runs on below the screen, the bar floats over it and gets
// a shadow; once its own place at the form's end is in view, it's flat.
const barEnd = ref(null)
const barStuck = ref(false)
const barWatch = new IntersectionObserver(([e]) => (barStuck.value = !e.isIntersecting))
watch(barEnd, (el, old) => {
  if (old) barWatch.unobserve(old)
  if (el) barWatch.observe(el)
})
onBeforeUnmount(() => barWatch.disconnect())

// Reset puts every unsaved change back, without asking: the toast offers
// Undo, which brings the changes back, as closing a query tab does.
function reset() {
  const edits = {}
  for (const k of changed.value) edits[k] = JSON.parse(JSON.stringify(form[k] ?? null))
  errors.value = {}
  for (const k of Object.keys(edits)) form[k] = JSON.parse(JSON.stringify(original.value[k] ?? null))
  const n = Object.keys(edits).length
  toast(`Reset ${n} ${n === 1 ? 'change' : 'changes'}.`, 'info', { label: 'Undo', run: () => Object.assign(form, edits) })
}

// Ctrl/Cmd+Enter saves from anywhere in the form.
function onKey(e) {
  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter' && editable.value && !saving.value) {
    e.preventDefault()
    save()
  }
}

async function save() {
  saving.value = true
  errors.value = {}
  try {
    if (creating.value) {
      const data = {}
      for (const [k, v] of Object.entries(form)) if (v !== null && v !== '') data[k] = v
      const saved = await api.create(t.value.name, data)
      original.value = JSON.parse(JSON.stringify(form)) // nothing unsaved any more
      toast(`${singular(t.value.label)} created.`, 'done')
      if (t.value.primary_key && saved.id !== undefined && saved.id !== null) router.replace(keepTrail(`/t/${t.value.name}/r/${encodeURIComponent(saved.id)}`, route.query))
      else router.push(`/t/${t.value.name}`)
    } else {
      if (!changed.value.length) return // the bar already says "No changes"
      const data = {}
      for (const k of changed.value) data[k] = form[k]
      row.value = await api.update(t.value.name, props.id, data)
      for (const [col, label] of Object.entries(row.value.labels || {})) rememberLabel(t.value.name, col, row.value.values[col], label)
      const newId = row.value.id
      fill(row.value.values)
      toast('Saved.', 'done')
      if (newId !== undefined && String(newId) !== props.id) router.replace(keepTrail(`/t/${t.value.name}/r/${encodeURIComponent(newId)}`, route.query))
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
// The open tab is in the address (?tab=), so a child opened from it can
// come back to it.
const tabKey = (r) => r.table + '.' + r.via
const tabFromQuery = () => Math.max(0, (t.value?.related || []).findIndex((r) => tabKey(r) === route.query.tab))
const openTab = ref(tabFromQuery())
const seenTabs = ref(new Set([openTab.value]))
watch(openTab, (i) => {
  seenTabs.value = new Set([...seenTabs.value, i])
  const key = i ? tabKey(t.value.related[i]) : undefined
  if (route.query.tab !== key) router.replace({ query: { ...route.query, tab: key } })
})
watch(() => props.id, () => {
  openTab.value = tabFromQuery()
  seenTabs.value = new Set([openTab.value])
})

// How many rows of each related table point here: on the tabs, in a line
// under the title, and in what Delete says it touches.
const counts = ref({})
const countsLoading = ref(false)
async function loadCounts() {
  counts.value = {}
  if (!t.value.related.length) return
  countsLoading.value = true
  try {
    counts.value = (await api.relatedCounts(t.value.name, props.id)).counts
  } catch {
    // the tabs work without numbers
  } finally {
    countsLoading.value = false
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
    toast(`${singular(t.value.label)} deleted.`, 'done')
    router.push(back.value.to)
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
    :back="back"
  />
  <div v-else>
    <router-link :to="back.to" class="a a-color-reset inline-flex flex-items-center flex-gap-4 text-body-3 text-secondary hover-text-primary margin-bottom-8">
      <Icon name="back" :size="14" /> {{ back.label }}
    </router-link>

    <div v-if="loadError" class="bg-red-light-1 text-red-dark-1 border border-subtle rounded-8 padding-x-16 padding-y-12 text-body-2">{{ loadError }}</div>

    <template v-else-if="creating || row">
      <PageHeader :title="title">
        <span v-if="!creating && countsLoading" class="skeleton">3 rows · 2 more rows</span>
        <template v-else-if="!creating && linked.length">
          <template v-for="(x, k) in linked" :key="x.i">{{ k ? ' · ' : '' }}<button type="button" class="a a-color-reset text-primary-1 text-body-3" @click="jumpTo(x.i)">{{ linkedWords()[k] }}</button></template>
        </template>
        <!-- The line stays, so the page doesn't move when the counts arrive. -->
        <template v-else-if="!creating && t.related.length">Nothing points to it yet.</template>
        <template v-else-if="creating && copiedFrom !== null">A copy of {{ copiedFrom }}. {{ copyNote }}</template>
        <template #actions>
          <router-link v-if="!creating && t.permissions.create" :to="withFrom(`/t/${t.name}/new?copy=${encodeURIComponent(props.id)}`, route.fullPath)" class="a text-body-2">Duplicate</router-link>
          <button v-if="!creating && t.permissions.delete" type="button" class="a a-color-reset text-body-2 text-red-dark-1" @click="remove">Delete</button>
        </template>
      </PageHeader>

      <form class="bg-raised border border-subtle rounded-8 padding-20 padding-16-xs" @submit.prevent="save" @keydown="onKey">
        <div class="flex flex-wrap flex-gutter-12">
          <div v-for="c in mainFields" :key="c.name" :class="fieldWidth(c)" class="margin-bottom-12" data-field>
            <div class="flex flex-items-center flex-justify-between flex-gap-8 margin-bottom-4">
              <label :for="'in-' + c.name" class="block text-body-3 font-weight-600 text-primary">
                {{ c.label }}<span v-if="c.required && !c.readonly" class="text-red-dark-1" aria-hidden="true"> *</span>
                <span v-if="c.hidden_by_default" class="text-body-4 text-muted font-weight-500"> · hidden by default</span>
                <!-- Stored in UTC, so typed in UTC. -->
                <span v-if="c.widget === 'datetime' && editable && !c.readonly" class="text-body-4 font-weight-500 text-muted"> · UTC</span>
              </label>
              <router-link v-if="pointsAt(c)" :to="withFrom(`/t/${pointsAt(c).name}/r/${encodeURIComponent(form[c.name])}`, route.fullPath)" class="a text-body-3 text-primary-1 text-nowrap">Open {{ singular(pointsAt(c).label) }} #{{ form[c.name] }}</router-link>
              <button v-if="canGenerate(c)" type="button" class="bg-transparent border-none padding-0 cursor-pointer text-body-3 font-weight-600 text-primary-1 hover-text-primary" @click="generate(c)">Generate</button>
            </div>
            <FileField v-if="c.widget === 'file'" :id="'in-' + c.name" :table="t.name" :column="editable ? c : { ...c, readonly: true }" :row-id="creating ? null : row.id" :model-value="form[c.name]" @changed="(v) => { form[c.name] = v; original[c.name] = v }" />
            <FieldInput v-else :id="'in-' + c.name" :table="t.name" :column="editable ? c : { ...c, readonly: true }" v-model="form[c.name]" :error="errors[c.name]" />
            <!-- The database's own note on the column, as help. -->
            <p v-if="c.comment" class="text-body-3 text-muted margin-top-4">{{ c.comment }}</p>
          </div>
        </div>
        <details v-if="systemFields.length" class="padding-y-8" @toggle="systemOpen = $event.target.open">
          <summary class="flex flex-items-center flex-wrap flex-gap-8 cursor-pointer text-body-3 text-muted padding-y-4">
            <Icon name="down" :size="14" class="rotate-when-open" />
            <span class="font-weight-600 text-secondary">System</span>
            <!-- The key facts while closed; open, they are right below. -->
            <template v-for="c in systemOpen ? [] : systemPeek" :key="c.name">
              <span aria-hidden="true">·</span>
              <span>{{ c.label }} <CellValue :col="c" :value="form[c.name]" empty="not set" /></span>
            </template>
          </summary>
          <div class="flex flex-wrap flex-gutter-12 padding-top-8">
            <div v-for="c in systemFields" :key="c.name" class="width-25 width-50-md width-100-xs margin-bottom-8">
              <div class="text-body-3 font-weight-600 text-muted margin-bottom-4">{{ c.label }}</div>
              <FieldInput :id="'in-' + c.name" :table="t.name" :column="{ ...c, readonly: true }" :model-value="form[c.name]" />
            </div>
          </div>
        </details>
        <!-- Stays at the bottom of the screen while the form scrolls. -->
        <div v-if="editable" data-actionbar :data-stuck="barStuck ? '' : null" class="flex flex-items-center flex-wrap flex-gap-12 border-top border-subtle padding-y-16 sticky bottom-0 z-2 bg-raised">
          <span v-if="missingRequired.length" class="flex flex-wrap flex-items-center flex-gap-4" aria-live="polite">
            <span class="text-body-3 text-secondary">Still needed:</span>
            <button v-for="c in missingRequired" :key="c.name" type="button" class="cursor-pointer text-body-3 font-weight-600 padding-x-8 padding-y-2 rounded-8 border border-subtle bg-base text-primary hover-border-primary-1" @click="focusField(c.name)">{{ c.label }}</button>
          </span>
          <span class="flex flex-items-center flex-gap-12 margin-left-auto">
          <span class="text-body-3 text-muted hidden-md">Ctrl/⌘ + Enter</span>
          <span v-if="!creating" class="text-body-3 text-muted">{{ changed.length ? `${changed.length} unsaved ${changed.length === 1 ? 'change' : 'changes'}` : 'No changes' }}</span>
          <button v-if="!creating && changed.length" type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface font-weight-600 padding-x-12" :disabled="saving" @click="reset">Reset</button>
          <button type="submit" class="button button-sm bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600 padding-x-20" :disabled="saving">
            {{ saving ? 'Saving...' : creating ? 'Create' : 'Save' }}
          </button>
          </span>
        </div>
        <!-- Seen only when the bar has reached its own place at the form's end. -->
        <div ref="barEnd" aria-hidden="true"></div>
      </form>

      <section v-if="!creating && t.related.length" ref="tabsEl" class="margin-top-24">
        <div class="tabs">
          <div class="flex flex-gap-24 border-bottom border-subtle overflow-x-auto">
            <label v-for="(r, i) in t.related" :key="r.table + r.via" class="tab padding-y-8 text-body-2 font-weight-600 text-nowrap">
              <input type="radio" name="related" :checked="i === openTab" @change="openTab = i">{{ r.label }}<span v-if="countOf(r) !== undefined" class="text-muted font-weight-500 margin-left-4">{{ countOf(r).toLocaleString() }}</span>
            </label>
          </div>
          <!-- The open tab's panel is shown here, not by Alloy's CSS tabs:
               those cover 12 tabs, and a table many others point to has more
               (a user with 39). -->
          <div v-for="(r, i) in t.related" v-show="i === openTab" :key="'p-' + r.table + r.via" class="padding-y-16" data-tab-panel>
            <RelatedList v-if="seenTabs.has(i)" :related="r" :parent-id="row.id" :expected="countOf(r)" />
          </div>
        </div>
      </section>
    </template>
    <div v-else class="skeleton" aria-busy="true" inert>
      <div class="margin-bottom-20">
        <div class="h5"><span>A record's name</span></div>
        <div v-if="t.related.length" class="text-body-3 margin-top-4"><span>3 rows · 2 more rows</span></div>
      </div>
      <div class="bg-raised border border-subtle rounded-8 padding-16">
        <div v-for="c in t.columns.slice(0, 6)" :key="c.name" class="margin-bottom-12">
          <div class="no-skeleton text-body-3 font-weight-600 text-primary margin-bottom-4">{{ c.label }}</div>
          <div class="field">&nbsp;</div>
        </div>
      </div>
    </div>

    <ConfirmDialog ref="confirm" />
  </div>
</template>
