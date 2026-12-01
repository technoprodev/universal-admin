<script setup>
import { computed, ref, watch, nextTick } from 'vue'
import { api, save } from '../api.js'
import { state, toast } from '../state.js'
import { statements, statementAt } from '../sql.js'
import PageHeader from '../components/PageHeader.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import Icon from '../components/Icon.vue'
import NotFound from './NotFound.vue'

// A scratchpad for SQL. The script stays in this browser as you type, so a
// closed tab or a restart loses nothing; Ctrl/Cmd+Enter runs the selection
// or the statement the cursor is in. What a query may do is decided by the
// database (the account's rights) and the config (query: read or write).
const KEY = 'ua-query-script:' + location.host + document.baseURI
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
const script = ref(load(KEY, '-- Ctrl+Enter (Cmd+Enter on a Mac) runs the statement your cursor is in.\nSELECT 1;\n'))
const history = ref(JSON.parse(load(HISTORY, '[]')))
const editor = ref(null)
const confirm = ref(null)

// Queries running in the database now (config processes: true), with a way
// to stop one; the database decides which this account sees and may stop.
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
async function stopProcess(p) {
  const ok = await confirm.value.ask('Stop this query?', `${p.account}, running for ${p.seconds}s:\n\n${p.query}`, 'Stop it')
  if (!ok) return
  try {
    await api.stopProcess(p.id)
    toast('Stopped.', 'done')
  } catch (e) {
    toast(e.message, 'error')
  }
  loadProcesses()
}
const result = ref(null)
const error = ref('')
const ran = ref('')
const running = ref(false)
const explained = ref(false) // the result is a plan, not rows
const fileInput = ref(null)

let saveTimer
watch(script, (s) => {
  clearTimeout(saveTimer)
  saveTimer = setTimeout(() => store(KEY, s), 300)
})

function remember(sql) {
  history.value = [sql, ...history.value.filter((h) => h !== sql)].slice(0, 20)
  store(HISTORY, JSON.stringify(history.value))
}

async function run(sql, allowChanges = false, explain = false) {
  running.value = true
  error.value = ''
  ran.value = sql
  explained.value = explain
  try {
    result.value = await api.query(sql, allowChanges, explain)
    if (!explain) remember(sql)
    return true
  } catch (e) {
    if (e.needsConfirm && !allowChanges) {
      running.value = false
      const ok = await confirm.value.ask('Change data?', `This query changes data, with your account's rights:\n\n${sql}`, 'Run it')
      return ok ? run(sql, true) : false
    }
    result.value = null
    error.value = e.message
    return false
  } finally {
    running.value = false
  }
}

function current() {
  const el = editor.value
  return statementAt(script.value, el?.selectionStart ?? 0, el?.selectionEnd ?? 0)
}

function runCurrent() {
  const st = current()
  if (!st) return toast('Nothing to run: write a query first.')
  run(st.text)
}

// How the database would run the statement, without running it.
function explainCurrent() {
  const st = current()
  if (!st) return toast('Nothing to explain: write a query first.')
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
  const list = statements(script.value)
  if (!list.length) return toast('Nothing to run: write a query first.')
  for (const [i, st] of list.entries()) {
    if (!(await run(st.text))) {
      if (list.length > 1) error.value = `Statement ${i + 1} of ${list.length}: ${error.value}`
      return
    }
  }
  if (list.length > 1) toast(`Ran ${list.length} statements.`, 'done')
}

function keydown(e) {
  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
    e.preventDefault()
    runCurrent()
  }
}

async function download() {
  const st = current()
  if (!st) return toast('Nothing to download: write a query first.')
  try {
    save(await api.queryCSV(st.text), 'query.csv')
  } catch (e) {
    toast(e.message, 'error')
  }
}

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
  if (explained.value) return `How the database would run it (nothing was run) · ${took}`
  if (r.changed !== null) return `${r.changed.toLocaleString()} ${r.changed === 1 ? 'row' : 'rows'} changed · ${took}`
  if (r.truncated) return `The first ${r.rows.length.toLocaleString()} rows · ${took} · Download CSV for all of them`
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

    <textarea
      ref="editor"
      v-model="script"
      class="field margin-bottom-8"
      data-mono
      rows="12"
      spellcheck="false"
      autocapitalize="off"
      aria-label="SQL"
      style="resize: vertical"
      @keydown="keydown"
    ></textarea>
    <div class="flex flex-items-center flex-wrap flex-gap-8 margin-bottom-16">
      <button type="button" class="button button-sm bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600 flex flex-items-center flex-gap-4 padding-x-12" :disabled="running" @click="runCurrent">
        <Icon name="play" :size="14" /> Run
      </button>
      <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface padding-x-12" :disabled="running" @click="runAll">Run all</button>
      <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface padding-x-12" :disabled="running" title="How the database would run it, without running it" @click="explainCurrent">Explain</button>
      <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface flex flex-items-center flex-gap-4 padding-x-12" @click="fileInput.click()">
        <Icon name="upload" :size="14" /> Open .sql file
      </button>
      <input ref="fileInput" type="file" accept=".sql,.txt,text/plain" hidden @change="openFile">
      <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface flex flex-items-center flex-gap-4 padding-x-12" @click="download">
        <Icon name="download" :size="14" /> Download CSV
      </button>
      <span class="text-body-3 text-muted margin-left-auto hidden-sm">Ctrl+Enter runs the statement your cursor is in, or the selection. Saved in this browser.</span>
    </div>

    <p v-if="running" class="text-body-2 text-muted">Running...</p>
    <div v-else-if="error" class="bg-red-light-1 text-red-dark-1 border border-subtle rounded-8 padding-x-16 padding-y-12 margin-bottom-16 text-body-2" data-mono style="white-space: pre-wrap">{{ error }}</div>
    <template v-else-if="result">
      <p class="text-body-3 text-muted margin-bottom-8">{{ summary }}</p>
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

    <details v-if="history.length" class="bg-raised border border-subtle rounded-8">
      <summary class="flex flex-items-center flex-gap-8 padding-x-16 padding-y-12 cursor-pointer">
        <span class="grow-1 text-body-2 font-weight-600 text-primary">Recent queries</span>
        <span class="text-body-3 text-muted">{{ history.length }}</span>
        <Icon name="down" :size="16" class="rotate-when-open text-muted" />
      </summary>
      <div class="border-top border-subtle padding-8">
        <button
          v-for="h in history"
          :key="h"
          type="button"
          class="block width-100 text-left bg-transparent border-none padding-x-8 padding-y-4 rounded-4 cursor-pointer text-body-3 text-secondary hover-bg-surface text-nowrap text-ellipsis"
          data-mono
          :title="'Add to the script: ' + h"
          @click="useAgain(h)"
        >{{ firstLine(h) }}</button>
      </div>
    </details>

    <details v-if="state.schema?.processes" class="bg-raised border border-subtle rounded-8 margin-top-12" @toggle="$event.target.open && loadProcesses()">
      <summary class="flex flex-items-center flex-gap-8 padding-x-16 padding-y-12 cursor-pointer">
        <span class="grow-1 text-body-2 font-weight-600 text-primary">Running in the database</span>
        <span v-if="processes" class="text-body-3 text-muted">{{ processes.length }}</span>
        <Icon name="down" :size="16" class="rotate-when-open text-muted" />
      </summary>
      <div class="border-top border-subtle padding-16">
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
                <td class="text-right"><button v-if="p.query" type="button" class="a a-color-reset bg-transparent border-none padding-0 cursor-pointer text-body-2 text-red-dark-1" @click="stopProcess(p)">Stop</button></td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </details>

    <ConfirmDialog ref="confirm" />
  </div>
</template>
