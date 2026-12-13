<script setup>
import { computed, ref } from 'vue'
import { api } from '../api.js'
import { state, toast } from '../state.js'
import { schemaForAI } from '../sql.js'
import Icon from '../components/Icon.vue'
import PageHeader from '../components/PageHeader.vue'

// Using this database with an AI, two ways. Copy: the tables and columns
// you can see, as text to paste into any AI so it writes SQL you run
// yourself; it gets no access. Connect: an AI tool reads the database
// itself through `universal-admin mcp`, read-only, as an account made for it.
const setup = ref(null)
api.setup().then((s) => (setup.value = s), () => {})

const tables = computed(() => state.schema?.tables || [])
const picked = ref(new Set(tables.value.map((t) => t.name)))
const filter = ref('')
const listed = computed(() => {
  const f = filter.value.trim().toLowerCase()
  return tables.value.filter((t) => !f || t.name.toLowerCase().includes(f) || (t.label || '').toLowerCase().includes(f))
})
function toggle(name) {
  const next = new Set(picked.value)
  next.has(name) ? next.delete(name) : next.add(name)
  picked.value = next
}
const pickAll = (on) => (picked.value = new Set(on ? tables.value.map((t) => t.name) : []))
const copyMissing = ref(false)
const allPicked = computed(() => tables.value.length > 0 && picked.value.size === tables.value.length)
const somePicked = computed(() => picked.value.size > 0 && !allPicked.value)

const text = computed(() => schemaForAI({ tables: tables.value.filter((t) => picked.value.has(t.name)) }, setup.value?.database || {}))
async function copy(value, what) {
  try {
    await navigator.clipboard.writeText(value)
    toast(`Copied ${what}.`, 'done')
  } catch {
    toast("Your browser didn't allow copying. Select the text and copy it instead.", 'error')
  }
}

// The address the AI tool connects with: this database, with an account
// made for the AI in place of yours (and its password left for you to fill).
const address = computed(() => {
  const d = setup.value?.database
  if (!d) return ''
  if (d.driver === 'sqlite') return `sqlite:${d.server}`
  return `${d.driver}://ai_reader:PASSWORD@${d.server}/${d.name}`
})
const serverName = computed(() => (setup.value?.database?.name || 'db').replace(/[^\w-]/g, '_'))
const claudeCode = computed(() => `claude mcp add ${serverName.value} -- /path/to/universal-admin mcp --db ${address.value}`)
const desktopJSON = computed(() =>
  JSON.stringify({ mcpServers: { [serverName.value]: { command: '/path/to/universal-admin', args: ['mcp', '--db', address.value] } } }, null, 2),
)
</script>

<template>
  <div>
    <PageHeader title="Use with AI">Two ways: paste the names into any AI, or let an AI tool read the database itself, read-only.</PageHeader>

    <section class="bg-raised border border-subtle rounded-8 padding-24 padding-16-sm margin-bottom-24">
      <h2 class="text-body-1 font-weight-700 text-primary margin-bottom-4">Copy for any AI</h2>
      <p class="text-body-2 text-secondary margin-bottom-16">The tables and columns you pick, with their kinds, links and choices, to paste into ChatGPT, Claude or any assistant so it writes SQL for this database. It gets the names only, no access. Hidden columns are left out.</p>
      <div class="flex flex-items-center flex-wrap flex-gap-8 margin-bottom-12">
        <input v-model="filter" type="search" class="field field-sm" style="max-width: 260px" placeholder="Find a table" aria-label="Find a table">
        <span class="text-body-3 text-muted">{{ picked.size }} of {{ tables.length }} tables</span>
      </div>
      <!-- One box for all: ticked when every table is, a dash when only some are. -->
      <label class="flex flex-items-center flex-gap-8 text-body-2 font-weight-600 text-primary cursor-pointer margin-bottom-8">
        <input type="checkbox" :checked="allPicked" :indeterminate="somePicked" @change="pickAll($event.target.checked)"> Select all
      </label>
      <div class="flex flex-wrap flex-gap-x-16 flex-gap-y-4 margin-bottom-16 overflow-y-auto" style="max-height: 180px">
        <label v-for="t in listed" :key="t.name" class="flex flex-items-center flex-gap-8 text-body-2 text-primary cursor-pointer" style="min-width: 180px">
          <input type="checkbox" :checked="picked.has(t.name)" @change="toggle(t.name)">
          <span data-mono>{{ t.name }}</span>
        </label>
      </div>
      <span v-if="copyMissing && !picked.size" class="error-message block margin-bottom-8">Tick at least one table to copy.</span>
      <!-- Copy sits in the box's corner, as on code blocks elsewhere. -->
      <div class="relative">
        <pre class="bg-surface border border-subtle rounded-8 padding-16 text-body-3 overflow-auto" style="max-height: 280px; white-space: pre-wrap; padding-right: 48px" aria-label="What gets copied">{{ text }}</pre>
        <button type="button" class="absolute inline-flex flex-items-center flex-justify-center size-32px rounded-4 bg-raised border border-subtle text-secondary hover-text-primary cursor-pointer" style="top: 8px; right: 8px" aria-label="Copy" title="Copy" @click="picked.size ? copy(text, `${picked.size} ${picked.size === 1 ? 'table' : 'tables'} for your AI`) : (copyMissing = true)"><Icon name="copy" :size="16" /></button>
      </div>
    </section>

    <section class="bg-raised border border-subtle rounded-8 padding-24 padding-16-sm">
      <h2 class="text-body-1 font-weight-700 text-primary margin-bottom-4">Connect Claude, Cursor and other AI tools</h2>
      <p class="text-body-2 text-secondary margin-bottom-16">Tools that speak MCP read the database themselves through Universal Admin: they list tables, search rows with links by name, and run SELECTs. They never change anything. They read as the account in the address, so its rights decide what they see: use an account made for the AI, with only view rights<template v-if="state.schema?.people"> (<router-link to="/people" class="a">Manage people</router-link> makes one)</template>.</p>
      <template v-if="address">
        <!-- Each block's Copy is a small icon in its corner: the code keeps
             nearly the full width, the heading stays a heading. -->
        <p class="text-body-2 font-weight-600 text-primary margin-bottom-8">Claude Code</p>
        <div class="relative margin-bottom-16">
          <pre class="bg-surface border border-subtle rounded-8 padding-12 text-body-3 overflow-auto" style="white-space: pre-wrap; overflow-wrap: anywhere; padding-right: 48px">{{ claudeCode }}</pre>
          <button type="button" class="absolute inline-flex flex-items-center flex-justify-center size-32px rounded-4 bg-raised border border-subtle text-secondary hover-text-primary cursor-pointer" style="top: 8px; right: 8px" aria-label="Copy" title="Copy" @click="copy(claudeCode, 'the command')"><Icon name="copy" :size="16" /></button>
        </div>
        <p class="text-body-2 font-weight-600 text-primary margin-bottom-8">Claude Desktop, Cursor and others: their MCP settings file</p>
        <div class="relative margin-bottom-12">
          <pre class="bg-surface border border-subtle rounded-8 padding-12 text-body-3 overflow-auto" style="padding-right: 48px">{{ desktopJSON }}</pre>
          <button type="button" class="absolute inline-flex flex-items-center flex-justify-center size-32px rounded-4 bg-raised border border-subtle text-secondary hover-text-primary cursor-pointer" style="top: 8px; right: 8px" aria-label="Copy" title="Copy" @click="copy(desktopJSON, 'the settings')"><Icon name="copy" :size="16" /></button>
        </div>
        <p class="text-body-3 text-muted">Put in the path to the program and the account's password. Hidden columns are hidden from lists, not from SQL: to keep the AI from a column, take the account's right to it away.</p>
      </template>
      <div v-else-if="!setup" class="skeleton" aria-busy="true" inert>
        <p class="text-body-2 margin-bottom-8"><span>Claude Code</span></p>
        <div class="rounded-8 padding-12 margin-bottom-16"><span>claude mcp add a_database -- /path/to/universal-admin mcp</span></div>
        <p class="text-body-2 margin-bottom-8"><span>Claude Desktop, Cursor and others</span></p>
        <div class="rounded-8 padding-12"><span>{ "mcpServers": { ... } }</span></div>
      </div>
    </section>
  </div>
</template>
