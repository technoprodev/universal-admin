<script setup>
import { computed, reactive, ref, watch, nextTick, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api.js'
import { download as startDownload, downloading } from '../download.js'
import { state, toast } from '../state.js'
import { statements, statementAt, suggest, writeFor } from '../sql.js'
import PageHeader from '../components/PageHeader.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import Icon from '../components/Icon.vue'
import NotFound from './NotFound.vue'

// A scratchpad for SQL, in tabs. The scripts stay in this browser as you
// type, so a closed browser tab or a restart loses nothing; Ctrl/Cmd+Enter
// runs the selection or the statement the cursor is in. What a query may do
// is decided by the database (the account's rights) and the config (query:
// read or write).
const TABS = 'ua-query-tabs:' + location.host + document.baseURI
const KEY = 'ua-query-script:' + location.host + document.baseURI // the one script from before tabs
const HISTORY = 'ua-query-history:' + location.host + document.baseURI
const load = (key, fallback) => {
  try {
    return localStorage.getItem(key) ?? fallback
  } catch {
    return fallback
  }
}
const store = (key, value) => {
  try {
    localStorage.setItem(key, value)
  } catch {
    // Private windows may refuse storage: the script lasts for this visit.
  }
}

const mode = computed(() => state.session?.query || 'read')
// Tabs: [{ id, name, script }] and the open one, kept as you type. Each
// tab's result lives only in this page (outcomes): running again brings it back.
let made = 0
const newId = () => Date.now().toString(36) + '-' + (made++).toString(36)
function loadTabs() {
  try {
    const v = JSON.parse(load(TABS, 'null'))
    if (v && Array.isArray(v.tabs) && v.tabs.length && v.tabs.every((t) => t && typeof t.id === 'string' && typeof t.name === 'string' && typeof t.script === 'string')) return v
  } catch {
    // a broken entry: start again
  }
  return { tabs: [{ id: newId(), name: 'Query 1', script: load(KEY, '-- Ctrl+Enter (Cmd+Enter on a Mac) runs the statement your cursor is in.\nSELECT 1;\n') }], open: null }
}
const saved = loadTabs()
const tabs = ref(saved.tabs)
const openId = ref(tabs.value.some((t) => t.id === saved.open) ? saved.open : tabs.value[0].id)
const tab = computed(() => tabs.value.find((t) => t.id === openId.value) || tabs.value[0])
const script = computed({ get: () => tab.value.script, set: (v) => (tab.value.script = v) })

const blank = () => ({ result: null, error: '', ran: '', explained: false, running: false, only: '', stop: null, since: 0, stopped: false, slow: false })
const outcomes = reactive(Object.fromEntries(tabs.value.map((t) => [t.id, blank()])))
const o = computed(() => outcomes[tab.value.id])
// History: the last 100 runs, newest first, each { sql, at, ms, rows,
// changed, error }; entries from before were plain strings.
function loadHistory() {
  try {
    const v = JSON.parse(load(HISTORY, '[]'))
    return Array.isArray(v) ? v.map((h) => (typeof h === 'string' ? { sql: h } : h)).filter((h) => h && typeof h.sql === 'string') : []
  } catch {
    return []
  }
}
const history = ref(loadHistory())
const historyFilter = ref('')
const shownHistory = computed(() => {
  const f = historyFilter.value.trim().toLowerCase()
  return f ? history.value.filter((h) => h.sql.toLowerCase().includes(f)) : history.value
})
function ago(at) {
  if (!at) return ''
  const s = Math.round((Date.now() - at) / 1000)
  if (s < 60) return 'just now'
  if (s < 3600) return `${Math.floor(s / 60)} min ago`
  if (s < 86400) return `${Math.floor(s / 3600)} h ago`
  return new Date(at).toLocaleDateString()
}
function outcome(h) {
  if (h.error) return 'error'
  const parts = []
  if (h.rows !== undefined) parts.push(`${h.rows.toLocaleString()} ${h.rows === 1 ? 'row' : 'rows'}`)
  if (h.changed !== undefined) parts.push(`${h.changed.toLocaleString()} changed`)
  if (h.ms !== undefined) parts.push(`${h.ms.toLocaleString()} ms`)
  return parts.join(' · ')
}

// The database's own SQL dialect, for the statements written for a table.
const driver = ref('sqlite')
api.setup().then((s) => (driver.value = s.database.driver), () => {})
const editor = ref(null)
const confirm = ref(null)

// Queries running in the database now (config processes: true), with a way
// to stop one; the database decides which this account sees and may stop.
// Which tab is open below the script: result, history or processes.
const below = ref('result')
watch(below, (v) => v === 'processes' && loadProcesses())
const processes = ref(null)
const processError = ref('')
async function loadProcesses() {
  processError.value = ''
  try {
    processes.value = (await api.processes()).processes
  } catch (e) {
    processError.value = e.message
  }
}
// Counted as the page opens, so the closed row already says whether anything
// is running; opening it asks again.
if (state.schema?.processes) loadProcesses()

async function stopProcess(p) {
  const ok = await confirm.value.ask('Stop this query?', `${p.account}, running for ${p.seconds}s:`, 'Stop it', true, '', p.query)
  if (!ok) return
  try {
    await api.stopProcess(p.id)
    toast('Stopped.', 'done')
  } catch (e) {
    toast(e.message, 'error')
  }
  loadProcesses()
}
const result = computed(() => o.value.result)
// How long the open tab's query has been running, in whole seconds.
const tick = ref(Date.now())
setInterval(() => o.value?.running && (tick.value = Date.now()), 1000)
const runningFor = computed(() => Math.max(0, Math.round((tick.value - (o.value?.since || tick.value)) / 1000)))
const error = computed(() => o.value.error)
const running = computed(() => o.value.running)
const fileInput = ref(null)

let saveTimer
watch(
  [tabs, openId],
  () => {
    clearTimeout(saveTimer)
    saveTimer = setTimeout(() => store(TABS, JSON.stringify({ tabs: tabs.value, open: openId.value })), 300)
  },
  { deep: true },
)

async function focusEditor() {
  await nextTick()
  editor.value?.focus()
}

function openTab(t) {
  openId.value = t.id
}

function newTab() {
  const n = Math.max(0, ...tabs.value.map((t) => Number(/^Query (\d+)$/.exec(t.name)?.[1] || 0))) + 1
  const t = { id: newId(), name: `Query ${n}`, script: '' }
  tabs.value.push(t)
  outcomes[t.id] = blank()
  openId.value = t.id
  focusEditor()
}

// Closing never asks: a tab with something in it can come back with Undo.
function closeTab(t) {
  const i = tabs.value.indexOf(t)
  if (i < 0) return
  tabs.value.splice(i, 1)
  let filler = null
  if (!tabs.value.length) {
    filler = { id: newId(), name: 'Query 1', script: '' }
    tabs.value.push(filler)
    outcomes[filler.id] = blank()
  }
  if (openId.value === t.id) openId.value = tabs.value[Math.min(i, tabs.value.length - 1)].id
  if (!t.script.trim()) return
  toast(`Closed ${t.name}.`, 'info', {
    label: 'Undo',
    run: () => {
      if (filler && !filler.script.trim()) tabs.value = tabs.value.filter((x) => x !== filler)
      tabs.value.splice(Math.min(i, tabs.value.length), 0, t)
      outcomes[t.id] ||= blank()
      openId.value = t.id
    },
  })
}

const tabMenu = ref(null)
function closeAll() {
  tabMenu.value?.hidePopover()
  const before = { tabs: tabs.value, open: openId.value }
  const fresh = { id: newId(), name: 'Query 1', script: '' }
  tabs.value = [fresh]
  outcomes[fresh.id] = blank()
  openId.value = fresh.id
  if (before.tabs.some((t) => t.script.trim())) {
    toast(`Closed ${before.tabs.length} ${before.tabs.length === 1 ? 'tab' : 'tabs'}.`, 'info', {
      label: 'Undo',
      run: () => {
        tabs.value = before.tabs
        for (const t of before.tabs) outcomes[t.id] ||= blank()
        openId.value = before.open
      },
    })
  }
  focusEditor()
}

// Clear empties the open tab: its script and its result.
function clearTab() {
  const t = tab.value
  const before = { script: t.script, outcome: { ...outcomes[t.id] } }
  if (!before.script.trim() && !before.outcome.result && !before.outcome.error) return focusEditor()
  t.script = ''
  outcomes[t.id] = blank()
  toast(`Cleared ${t.name}.`, 'info', {
    label: 'Undo',
    run: () => {
      t.script = before.script
      outcomes[t.id] = before.outcome
    },
  })
  focusEditor()
}

// Double-click a tab to rename it; Enter or leaving keeps the name, Esc doesn't.
const renaming = ref(null)
const newName = ref('')
async function startRename(t) {
  renaming.value = t.id
  newName.value = t.name
  await nextTick()
  const el = document.getElementById('rename-tab')
  el?.focus()
  el?.select()
}
function endRename(keep) {
  const t = tabs.value.find((x) => x.id === renaming.value)
  if (t && keep && newName.value.trim()) t.name = newName.value.trim().slice(0, 40)
  renaming.value = null
}

function remember(sql, how = {}) {
  history.value = [{ sql, at: Date.now(), ...how }, ...history.value.filter((h) => h.sql !== sql)].slice(0, 100)
  store(HISTORY, JSON.stringify(history.value))
}

// Clearing the history asks nothing: the toast offers Undo.
function clearHistory() {
  const before = history.value
  history.value = []
  store(HISTORY, '[]')
  toast('Cleared the history.', 'info', {
    label: 'Undo',
    run: () => {
      history.value = before
      store(HISTORY, JSON.stringify(before))
    },
  })
}

// run runs sql for the open tab; its answer goes to that tab even if
// another is open by the time it comes back.
async function run(sql, allowChanges = false, explain = false, out = o.value) {
  below.value = 'result'
  out.running = true
  out.error = ''
  out.ran = sql
  out.explained = explain
  out.stopped = false
  // Stop ends the request, and the server ends the query in the database.
  const stopper = new AbortController()
  out.stop = () => stopper.abort()
  out.since = Date.now()
  // A quick run swaps the old result for the new one; only one that takes
  // a moment shows Running instead, so a fast query doesn't blink.
  out.slow = false
  const slowTimer = setTimeout(() => (out.slow = true), 300)
  try {
    out.result = await api.query(sql, allowChanges, explain, stopper.signal)
    const r = out.result
    if (!explain) remember(sql, { ms: r.took_ms, ...(r.changed != null ? { changed: r.changed } : { rows: r.rows?.length ?? 0 }) })
    return true
  } catch (e) {
    if (e?.name === 'AbortError') {
      out.result = null
      out.stopped = true
      out.error = 'Stopped. The database ended the query.'
      return false
    }
    if (e.needsConfirm && !allowChanges) {
      out.running = false
      const ok = await confirm.value.ask('Change data?', "This query changes data, with your account's rights:", 'Run it', true, '', sql)
      return ok ? run(sql, true, false, out) : false
    }
    out.result = null
    out.error = e.message
    if (!explain) remember(sql, { error: e.message })
    return false
  } finally {
    clearTimeout(slowTimer)
    out.running = false
    out.slow = false
    out.stop = null
  }
}

function current() {
  const el = editor.value
  return statementAt(script.value, el?.selectionStart ?? 0, el?.selectionEnd ?? 0)
}

function runCurrent() {
  const st = current()
  if (!st) return toast('Nothing to run: write a query first.')
  const el = editor.value
  const selected = el && el.selectionEnd > el.selectionStart
  const n = statements(script.value).length
  o.value.only = !selected && n > 1 ? `Ran 1 of ${n} statements, the one at your cursor. Run all runs every one.` : ''
  run(st.text)
}

// How the database would run the statement, without running it.
function explainCurrent() {
  const st = current()
  if (!st) return toast('Nothing to explain: write a query first.')
  o.value.only = ''
  run(st.text, false, true)
}

// A .sql file from this computer goes at the end of the script, to read
// through and run statement by statement or all at once.
async function openFile(e) {
  const f = e.target.files?.[0]
  e.target.value = ''
  if (!f) return
  if (f.size > 2 * 1024 * 1024) return toast('That file is over 2 MB: run it with the database\'s own tools instead.', 'error')
  const text = (await f.text()).trim()
  script.value = script.value.trim() ? script.value.trimEnd() + '\n\n' + text + '\n' : text + '\n'
  toast(`Added ${f.name} to the end of the script.`, 'done')
}

async function runAll() {
  o.value.only = ''
  const list = statements(script.value)
  if (!list.length) return toast('Nothing to run: write a query first.')
  const out = o.value
  for (const [i, st] of list.entries()) {
    if (!(await run(st.text, false, false, out))) {
      if (list.length > 1 && out.error) out.error = `Statement ${i + 1} of ${list.length}: ${out.error}${out.stopped ? ' The statements after it didn\'t run.' : ''}`
      return
    }
  }
  if (list.length > 1) toast(`Ran ${list.length} statements.`, 'done')
}

function keydown(e) {
  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
    e.preventDefault()
    closeHints()
    runCurrent()
    return
  }
  // Ctrl+Space asks for names wherever the cursor is.
  if (e.ctrlKey && (e.key === ' ' || e.code === 'Space')) {
    e.preventDefault()
    updateHints(null, true)
    return
  }
  // The names offered while typing: arrows move, Tab or Enter picks, Esc closes.
  if (!hints.items.length) return
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    const n = hints.items.length
    hints.active = (hints.active + (e.key === 'ArrowDown' ? 1 : n - 1)) % n
    nextTick(() => document.querySelector('[aria-label=Names] [aria-selected=true]')?.scrollIntoView({ block: 'nearest' }))
  } else if (e.key === 'Tab' || e.key === 'Enter') {
    e.preventDefault()
    pick(hints.items[hints.active])
  } else if (e.key === 'Escape') {
    e.preventDefault()
    closeHints()
  }
}

// Table and column names offered as you type (sql.js suggest), in a list at
// the cursor.
const hints = reactive({ items: [], active: 0, from: 0, to: 0, left: 0, top: 0 })
function closeHints() {
  hints.items = []
}
function updateHints(e, force = false) {
  const el = editor.value
  if (!el || (e && e.inputType && e.inputType.startsWith('delete'))) return closeHints()
  const r = suggest(script.value, el.selectionStart, state.schema, force ? 100 : 8, force) // asked for: all of them, in a scrolling list
  if (!r.items.length || el.selectionStart !== el.selectionEnd) return closeHints()
  const at = caretAt(el, r.from)
  Object.assign(hints, { items: r.items, active: 0, from: r.from, to: r.to, left: Math.max(0, Math.min(at.left, el.clientWidth - 260)), top: at.top })
}
async function pick(item) {
  const name = item.name
  script.value = script.value.slice(0, hints.from) + name + script.value.slice(hints.to)
  const cursor = hints.from + name.length
  closeHints()
  await nextTick()
  const el = editor.value
  el.focus()
  el.selectionStart = el.selectionEnd = cursor
}
// caretAt is where a position in a textarea sits on screen, relative to the
// textarea: a hidden copy with the same text and style measures it.
function caretAt(el, pos) {
  const style = getComputedStyle(el)
  const copy = document.createElement('div')
  for (const p of ['boxSizing', 'width', 'fontFamily', 'fontSize', 'fontWeight', 'lineHeight', 'letterSpacing', 'paddingTop', 'paddingRight', 'paddingBottom', 'paddingLeft', 'borderTopWidth', 'borderRightWidth', 'borderBottomWidth', 'borderLeftWidth', 'tabSize']) copy.style[p] = style[p]
  Object.assign(copy.style, { position: 'absolute', visibility: 'hidden', whiteSpace: 'pre-wrap', overflowWrap: 'break-word', top: '0', left: '-9999px' })
  copy.textContent = el.value.slice(0, pos)
  const mark = document.createElement('span')
  mark.textContent = '\u200b'
  copy.appendChild(mark)
  document.body.appendChild(copy)
  const line = parseFloat(style.lineHeight) || parseFloat(style.fontSize) * 1.4
  const at = { left: mark.offsetLeft - el.scrollLeft, top: mark.offsetTop - el.scrollTop + line + 2 }
  copy.remove()
  return at
}

const downloadMenu = ref(null)
async function download(format) {
  const sql = o.value.ran || current()?.text
  if (!sql) return toast('Nothing to download: run a query first.')
  toast('Preparing the download. Many rows can take a minute.')
  try {
    await startDownload(`query.${format}`, () => api.queryFile(sql, format))
  } catch (e) {
    toast(e.message, 'error')
  }
}

// A statement written for a table goes at the end of the script, to read
// through, finish (the values, the WHERE) and run.
const writeTable = ref('')
const writeMenu = ref(null)
const writeMissing = ref(false)
async function writeStatement(kind) {
  const t = state.schema?.tables.find((x) => x.name === writeTable.value)
  if (!t) {
    writeMissing.value = true
    return document.getElementById('write-table')?.focus()
  }
  writeMenu.value?.hidePopover()
  await addText(writeFor(kind, t, driver.value))
}
async function addText(text) {
  script.value = script.value.trim() ? script.value.replace(/\s*$/, '') + '\n\n' + text + '\n' : text + '\n'
  await nextTick()
  const el = editor.value
  el?.focus()
  if (el) el.selectionStart = el.selectionEnd = script.value.length - 1
}

// /query?table=orders (a table's menu): a new tab with its SELECT.
const route = useRoute()
const router = useRouter()
onMounted(async () => {
  const name = route.query.table
  if (typeof name !== 'string') return
  const t = state.schema?.tables.find((x) => x.name === name)
  router.replace({ query: {} })
  if (!t) return
  await api.setup().then((s) => (driver.value = s.database.driver), () => {})
  const id = newId()
  tabs.value.push({ id, name: t.label, script: writeFor('select', t, driver.value) + '\n' })
  outcomes[id] = blank()
  openId.value = id
  await nextTick()
  runCurrent()
})

async function useAgain(sql) {
  script.value = script.value.replace(/\s*$/, '') + '\n\n' + sql + ';\n'
  await nextTick()
  const el = editor.value
  el.focus()
  el.selectionStart = el.selectionEnd = script.value.length - 2
}

const summary = computed(() => {
  const r = result.value
  if (!r) return ''
  const took = `${r.took_ms.toLocaleString()} ms`
  if (o.value.explained) return `How the database would run it (nothing was run) · ${took}`
  if (r.changed !== null) return `${r.changed.toLocaleString()} ${r.changed === 1 ? 'row' : 'rows'} changed · ${took}`
  if (r.truncated) return `The first ${r.rows.length.toLocaleString()} rows · ${took} · Download for all of them`
  return `${r.rows.length.toLocaleString()} ${r.rows.length === 1 ? 'row' : 'rows'} · ${took}`
})
const firstLine = (sql) => sql.split('\n').find((l) => l.trim()) || sql
</script>

<template>
  <NotFound v-if="mode === 'off'" title="No query page" detail="The config turns the query page off (query: off)." />
  <div v-else>
    <PageHeader title="Query">
      <template v-if="mode === 'write'">Queries may change data where your database account is allowed to; you'll be asked first.</template>
      <template v-else>Read-only: queries can't change data, whatever your account may do.</template>
    </PageHeader>

    <!-- Tabs, each its own script and result. Double-click one to rename it. -->
    <div class="flex flex-items-center flex-gap-8 border-bottom border-subtle margin-bottom-12">
      <div class="flex flex-gap-16 overflow-x-auto min-width-0" role="radiogroup" aria-label="Query tabs">
        <label v-for="t in tabs" :key="t.id" class="tab flex flex-items-center flex-gap-4 padding-y-8 text-body-2 font-weight-600 text-nowrap" @dblclick="startRename(t)">
          <input type="radio" name="query-tab" :checked="t.id === tab.id" :aria-label="t.name" @change="openTab(t)">
          <input v-if="renaming === t.id" id="rename-tab" v-model="newName" class="field field-sm" style="position: relative; z-index: 2; width: 140px; opacity: 1" aria-label="Tab name" @keydown.enter.prevent="endRename(true)" @keydown.esc.prevent="endRename(false)" @blur="endRename(true)" @click.stop>
          <span v-else>{{ t.name }}</span>
          <span v-if="outcomes[t.id]?.running" class="text-muted font-weight-500" aria-label="running">…</span>
          <button type="button" class="inline-flex bg-transparent border-none padding-2 rounded-4 cursor-pointer text-muted hover-text-primary hover-bg-surface relative z-2" :aria-label="'Close ' + t.name" :title="'Close ' + t.name" @click.prevent.stop="closeTab(t)"><Icon name="close" :size="12" /></button>
        </label>
      </div>
      <button type="button" class="inline-flex bg-transparent border-none padding-4 rounded-4 cursor-pointer text-muted hover-text-primary hover-bg-surface shrink-0" aria-label="New tab" title="New tab" @click="newTab"><Icon name="plus" :size="16" /></button>
      <button v-if="tabs.length > 1" type="button" popovertarget="query-menu" class="inline-flex bg-transparent border-none padding-4 margin-left-auto rounded-4 cursor-pointer text-muted hover-text-primary hover-bg-surface shrink-0" aria-label="More tab actions"><Icon name="more" :size="16" /></button>
      <div id="query-menu" ref="tabMenu" popover class="menu menu-end padding-4 bg-raised border border-subtle rounded-8 shadow-3">
        <button type="button" class="flex flex-items-center flex-gap-8 width-100 text-left bg-transparent border-none padding-x-12 padding-y-8 rounded-4 cursor-pointer text-body-2 text-primary hover-bg-surface text-nowrap" @click="closeAll">
          <Icon name="close" :size="16" /> Close all tabs
        </button>
      </div>
    </div>

    <div class="relative margin-bottom-8">
      <textarea
        ref="editor"
        v-model="script"
        class="field"
        data-mono
        rows="12"
        spellcheck="false"
        autocapitalize="off"
        aria-label="SQL"
        aria-autocomplete="list"
        :aria-expanded="hints.items.length > 0"
        @keydown="keydown"
        @input="updateHints"
        @click="closeHints"
        @blur="closeHints"
      ></textarea>
      <div v-if="hints.items.length" data-suggest class="absolute z-4 padding-4 bg-raised border border-subtle rounded-8 shadow-3" :style="{ left: hints.left + 'px', top: hints.top + 'px', minWidth: '220px' }" role="listbox" aria-label="Names">
        <button
          v-for="(h, i) in hints.items"
          :key="h.kind + h.of + h.name"
          type="button"
          role="option"
          :aria-selected="i === hints.active"
          class="flex flex-items-center flex-justify-between flex-gap-16 width-100 text-left bg-transparent border-none padding-x-12 padding-y-4 rounded-4 cursor-pointer text-body-2 text-primary hover-bg-surface"
          @mousedown.prevent
          @click="pick(h)"
          @mouseenter="hints.active = i"
        >
          <span data-mono>{{ h.name }}</span>
          <span class="text-body-4 text-muted">{{ h.kind === 'table' ? 'table' : h.of }}</span>
        </button>
      </div>
    </div>
    <p class="text-body-4 text-muted margin-bottom-12 hidden-sm">Ctrl+Enter runs the statement your cursor is in, or the selection. Names are suggested as you type, or with Ctrl+Space. Saved in this browser.</p>
    <!-- Tools for the script on the left; running it on the right, Run last. -->
    <div class="flex flex-items-center flex-wrap flex-gap-8 margin-bottom-16">
      <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface flex flex-items-center flex-gap-4 padding-x-12" @click="fileInput.click()">
        <Icon name="upload" :size="14" /> Open .sql file
      </button>
      <input ref="fileInput" type="file" accept=".sql,.txt,text/plain" hidden @change="openFile">
      <button type="button" popovertarget="write-menu" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface flex flex-items-center flex-gap-4 padding-x-12" title="A ready SELECT, INSERT, UPDATE or DELETE for a table, in this database's SQL">
        <Icon name="edit" :size="14" /> Generate SQL
      </button>
      <div id="write-menu" ref="writeMenu" popover class="menu padding-12 bg-raised border border-subtle rounded-8 shadow-3" style="min-width: 260px">
        <label class="block text-body-3 font-weight-600 text-primary margin-bottom-4" for="write-table">Table</label>
        <select id="write-table" v-model="writeTable" class="field field-sm margin-bottom-12" :aria-invalid="writeMissing && !writeTable ? 'true' : null">
          <option value="" disabled>Pick a table</option>
          <option v-for="t in state.schema?.tables || []" :key="t.name" :value="t.name">{{ t.label }}</option>
        </select>
        <span v-if="writeMissing && !writeTable" class="error-message block margin-bottom-8">Pick a table first.</span>
        <div class="flex flex-wrap flex-gap-4">
          <button v-for="k in ['select', 'insert', 'update', 'delete']" :key="k" type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface padding-x-12" @click="writeStatement(k)">{{ k.toUpperCase() }}</button>
        </div>
      </div>
      <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface padding-x-12" title="Empty this tab: its script and its result" @click="clearTab">Clear</button>
      <div class="flex flex-items-center flex-gap-8 margin-left-auto">
        <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface padding-x-12" :disabled="running" title="How the database would run it, without running it" @click="explainCurrent">Explain</button>
        <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface padding-x-12" :disabled="running" @click="runAll">Run all</button>
        <button v-if="running" type="button" class="button button-sm bg-raised border-subtle text-red-dark-1 hover-bg-surface font-weight-600 flex flex-items-center flex-gap-4 padding-x-12" title="End the query in the database" @click="o.stop?.()">
          <Icon name="close" :size="14" /> Stop
        </button>
        <button type="button" class="button button-sm bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600 flex flex-items-center flex-gap-4 padding-x-12" v-else @click="runCurrent">
          <Icon name="play" :size="14" /> Run
        </button>
      </div>
    </div>

    <!-- Below the script: its result, the history, and what's running in the
         database, as tabs; running something comes back to Result. -->
    <div class="flex flex-gap-24 border-bottom border-subtle margin-bottom-12 overflow-x-auto" role="radiogroup" aria-label="Result, history and running queries">
      <label class="tab padding-y-8 text-body-2 font-weight-600 text-nowrap"><input v-model="below" type="radio" name="query-below" value="result">Result</label>
      <label class="tab padding-y-8 text-body-2 font-weight-600 text-nowrap"><input v-model="below" type="radio" name="query-below" value="history">History<span v-if="history.length" class="text-muted font-weight-500 margin-left-4">{{ history.length }}</span></label>
      <label v-if="state.schema?.processes" class="tab padding-y-8 text-body-2 font-weight-600 text-nowrap"><input v-model="below" type="radio" name="query-below" value="processes">Running in the database<span v-if="processes" class="text-muted font-weight-500 margin-left-4">{{ processes.length }}</span></label>
    </div>

    <div v-show="below === 'result'">
    <p v-if="!running && o.only && (error || result)" class="text-body-3 text-secondary margin-bottom-8">{{ o.only }}</p>
    <!-- While running and once done, the status line is the same row at the
         same height and size, so nothing jumps when the rows arrive. -->
    <div v-if="running && (o.slow || !result)" class="flex flex-items-center flex-gap-8 margin-bottom-8">
      <p class="grow-1 min-width-0 text-body-3 text-muted">Running... {{ runningFor }} s</p>
      <span class="button button-sm" style="visibility: hidden; width: 0; padding-left: 0; padding-right: 0; border-left-width: 0; border-right-width: 0; overflow: hidden" aria-hidden="true">&#8203;</span>
    </div>
    <div v-else-if="error" class="bg-red-light-1 text-red-dark-1 border border-subtle rounded-8 padding-x-16 padding-y-12 margin-bottom-16 text-body-2 text-pre-wrap" data-mono>{{ error }}</div>
    <template v-else-if="result">
      <div class="flex flex-items-center flex-gap-8 margin-bottom-8">
        <p class="grow-1 min-width-0 text-body-3 text-muted">{{ summary }}</p>
        <template v-if="result.rows?.length && !o.explained">
          <button type="button" popovertarget="download-menu" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface flex flex-items-center flex-gap-4 padding-x-12 shrink-0">
            <Icon name="download" :size="14" /> {{ downloading.name ? 'Preparing...' : 'Download' }} <Icon name="down" :size="12" class="text-muted" />
          </button>
          <div id="download-menu" ref="downloadMenu" popover class="menu menu-end padding-4 bg-raised border border-subtle rounded-8 shadow-3">
            <button v-for="[f, word] in [['xlsx', 'Excel'], ['csv', 'CSV']]" :key="f" type="button" class="flex flex-items-center flex-gap-8 width-100 text-left bg-transparent border-none padding-x-12 padding-y-8 rounded-4 cursor-pointer text-body-2 text-primary hover-bg-surface text-nowrap" @click="downloadMenu?.hidePopover(); download(f)">
              <Icon name="download" :size="16" /> {{ word }}, every row
            </button>
          </div>
        </template>
        <span v-else class="button button-sm" style="visibility: hidden; width: 0; padding-left: 0; padding-right: 0; border-left-width: 0; border-right-width: 0; overflow: hidden" aria-hidden="true">&#8203;</span>
      </div>
      <div v-if="result.columns.length" class="relative overflow-x-auto bg-raised border border-subtle rounded-8 margin-bottom-16" tabindex="0" role="region" aria-label="Query result" style="max-height: 60vh">
        <table class="table table-compact text-body-2">
          <thead>
            <tr>
              <th v-for="(c, i) in result.columns" :key="i" class="text-left text-nowrap text-body-3 font-weight-500 text-muted">{{ c }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, ri) in result.rows" :key="ri">
              <td v-for="(v, ci) in row" :key="ci" data-clip :class="v === null ? 'text-muted' : 'text-secondary'">{{ v === null ? 'NULL' : v }}</td>
            </tr>
          </tbody>
        </table>
        <p v-if="!result.rows.length" class="padding-16 text-center text-body-2 text-secondary">No rows.</p>
      </div>
    </template>
    <p v-else class="text-body-2 text-secondary">Run a query to see its result here.</p>
    </div>

    <div v-show="below === 'history'">
      <p v-if="!history.length" class="text-body-2 text-secondary">Nothing run yet. Each run is kept here, in this browser, to use again.</p>
      <template v-else>
        <div class="flex flex-items-center flex-gap-12 margin-bottom-8">
          <input v-model="historyFilter" type="search" class="field field-sm" style="max-width: 320px" placeholder="Find in the history" aria-label="Find in the history">
          <button type="button" class="a text-body-3 font-weight-600 margin-left-auto" @click="clearHistory">Clear the history</button>
        </div>
        <button
          v-for="h in shownHistory"
          :key="h.sql"
          type="button"
          class="flex flex-items-center flex-gap-12 width-100 text-left bg-transparent border-none padding-x-8 padding-y-4 rounded-4 cursor-pointer text-body-3 hover-bg-surface"
          :title="'Add to the script: ' + h.sql"
          @click="useAgain(h.sql)"
        >
          <span class="grow-1 min-width-0 text-secondary text-nowrap text-ellipsis" data-mono>{{ firstLine(h.sql) }}</span>
          <span class="shrink-0 text-nowrap" :class="h.error ? 'text-red-dark-1' : 'text-muted'" :title="h.error || ''">{{ [ago(h.at), outcome(h)].filter(Boolean).join(' · ') }}</span>
        </button>
        <p v-if="!shownHistory.length" class="text-body-3 text-muted padding-x-8 padding-y-4">Nothing matches.</p>
      </template>
    </div>

    <div v-if="state.schema?.processes" v-show="below === 'processes'">
        <div class="flex flex-items-center flex-gap-8 margin-bottom-12">
          <p class="grow-1 text-body-3 text-muted">Other sessions on this database, as your account may see them. Stop ends the query, not the session.</p>
          <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface padding-x-12" @click="loadProcesses">Refresh</button>
        </div>
        <p v-if="processError" class="text-body-2 text-red-dark-1">{{ processError }}</p>
        <p v-else-if="processes && !processes.length" class="text-body-2 text-secondary">Nothing else is running.</p>
        <div v-else-if="processes" class="overflow-x-auto">
          <table class="table table-compact text-body-2">
            <thead>
              <tr><th class="text-left text-muted font-weight-500 text-body-3">Account</th><th class="text-left text-muted font-weight-500 text-body-3">State</th><th class="text-right text-muted font-weight-500 text-body-3">For</th><th class="text-left text-muted font-weight-500 text-body-3">Query</th><th></th></tr>
            </thead>
            <tbody>
              <tr v-for="p in processes" :key="p.id">
                <td class="text-nowrap">{{ p.account }}</td>
                <td class="text-nowrap text-secondary">{{ p.state || '—' }}</td>
                <td class="text-right text-nowrap text-secondary">{{ p.seconds }}s</td>
                <td data-clip data-mono :title="p.query">{{ p.query || '—' }}</td>
                <td class="text-right"><button v-if="p.query" type="button" class="a a-color-reset text-body-2 text-red-dark-1" @click="stopProcess(p)">Stop</button></td>
              </tr>
            </tbody>
          </table>
        </div>
    </div>

    <ConfirmDialog ref="confirm" />
  </div>
</template>
