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
const editable = computed(() => (creating.value ? t.value.permissions.create : t.value.permissions.update))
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

const confirm = ref(null)
async function remove() {
  const ok = await confirm.value.ask(`Delete ${title.value}?`, `This removes it from ${t.value.label} for good.`)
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
  <div v-else style="max-width: 960px">
    <router-link :to="`/t/${t.name}`" class="a a-color-reset inline-flex flex-items-center flex-gap-4 text-body-3 text-secondary hover-text-primary margin-bottom-8">
      <Icon name="back" :size="14" /> Back to {{ t.label }}
    </router-link>

    <div v-if="loadError" class="bg-red-light-1 text-red-dark-1 border border-subtle rounded-8 padding-x-16 padding-y-12 text-body-2">{{ loadError }}</div>

    <template v-else-if="creating || row">
      <PageHeader :title="title">
        <template #actions>
          <button v-if="!creating && t.permissions.delete" type="button" class="inline-flex flex-items-center flex-gap-4 bg-transparent border-none padding-0 cursor-pointer text-body-2 font-weight-600 text-red-dark-1 hover-text-primary" @click="remove">
            <Icon name="trash" :size="14" /> Delete
          </button>
        </template>
      </PageHeader>

      <form class="bg-raised border border-subtle rounded-8 padding-20 padding-16-xs" @submit.prevent="save">
        <div class="flex flex-wrap flex-gutter-12">
          <div v-for="c in fields" :key="c.name" :class="c.widget === 'textarea' || c.widget === 'json' ? 'width-100' : 'width-50 width-100-sm'" class="margin-bottom-12">
            <label :for="'in-' + c.name" class="block text-body-3 font-weight-600 text-primary margin-bottom-4">
              {{ c.label }}<span v-if="c.required && !c.readonly" class="text-red-dark-1" aria-hidden="true"> *</span>
            </label>
            <FieldInput :id="'in-' + c.name" :table="t.name" :column="editable ? c : { ...c, readonly: true }" v-model="form[c.name]" :error="errors[c.name]" />
          </div>
        </div>
        <div v-if="editable" class="flex flex-items-center flex-gap-12 border-top border-subtle padding-top-12">
          <button type="submit" class="button button-sm bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600 padding-x-20" :disabled="saving">
            {{ saving ? 'Saving...' : creating ? 'Create' : 'Save' }}
          </button>
          <span v-if="!creating && changed.length" class="text-body-3 text-muted">{{ changed.length }} unsaved {{ changed.length === 1 ? 'change' : 'changes' }}</span>
        </div>
      </form>

      <section v-if="!creating && t.related.length" class="margin-top-24">
        <div class="tabs">
          <div class="flex flex-gap-24 border-bottom border-subtle overflow-x-auto">
            <label v-for="(r, i) in t.related" :key="r.table + r.via" class="tab padding-y-8 text-body-2 font-weight-600 text-nowrap">
              <input type="radio" name="related" :checked="i === openTab" @change="openTab = i">{{ r.label }}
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
