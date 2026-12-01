<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { api } from '../api.js'
import { state, table, column, toast } from '../state.js'
import { rightsLines, editable, draftOf, changesOf, changeWords, newPassword } from '../people.js'
import PageHeader from '../components/PageHeader.vue'
import SidePanel from '../components/SidePanel.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import Icon from '../components/Icon.vue'
import NotFound from './NotFound.vue'

// Who can do what in this database, from its own accounts and rights, and
// for accounts that may manage accounts, the place to change them. Rights
// this page can't put as view, add, edit or delete (from a group, row
// rules) are listed as set elsewhere and never touched.
const accounts = ref(null)
const error = ref('')
const confirm = ref(null)

onMounted(async () => {
  if (!state.schema?.people) return
  if (!state.session?.user) api.setup().then((s) => (fixedAccount.value = s.login.account), () => {})
  try {
    accounts.value = (await api.people()).accounts
  } catch (e) {
    error.value = e.message
  }
})

const labelOf = (t) => table(t)?.label || t
const labelOfColumn = (t, c) => column(table(t), c)?.label || c
const people = computed(() => (accounts.value || []).filter((a) => a.can_login))
const groups = computed(() => (accounts.value || []).filter((a) => !a.can_login))
// The account in use: the logged-in one, or, with no login, the one the
// config runs as (from the setup).
const fixedAccount = ref('')
const me = computed(() => state.session?.user || fixedAccount.value)
const tables = computed(() => state.schema?.tables || [])
const VERBS = [
  ['view', 'View'],
  ['add', 'Add'],
  ['edit', 'Edit'],
  ['delete', 'Delete'],
]

// The editor: one account's rights as checkboxes, a new password, and for a
// new account its name.
const panel = ref(null)
const ed = reactive({ account: null, name: '', password: '', before: null, draft: null, open: {}, errors: {} })

function edit(a) {
  ed.account = a
  ed.name = a ? a.name : ''
  ed.password = ''
  ed.errors = {}
  ed.open = {}
  ed.before = draftOf(a, tables.value)
  ed.draft = draftOf(a, tables.value)
  panel.value.open()
}

// Editing or deleting finds rows by their key first, so it takes viewing.
function toggle(t, key, on) {
  const r = t === null ? ed.draft.every : ed.draft.tables[t]
  r[key] = on
  if (on && (key === 'edit' || key === 'delete')) r.view = true
  if (!on && key === 'view') r.edit = r.delete = false
}
const fromEvery = (key) => !!ed.draft?.every[key]

async function save() {
  ed.errors = {}
  const creating = !ed.account
  const changes = changesOf(ed.before, ed.draft)
  const words = changeWords(ed.before, changes, labelOf, labelOfColumn)
  if (creating && !ed.password) ed.errors.password = 'A new account needs a password.'
  if (creating && !ed.name) ed.errors.name = 'Name the account.'
  if (Object.keys(ed.errors).length) return
  if (!creating && ed.password) words.push('New password')
  if (creating) words.unshift(`Create the account ${ed.name}`)
  if (!words.length) return panel.value.close()
  const who = creating ? ed.name : ed.account.name
  const ok = await confirm.value.ask(creating ? 'Create this account?' : `Change ${who}?`, words.join('\n'), creating ? 'Create' : 'Change', false)
  if (!ok) return
  try {
    if (creating) await api.createAccount({ name: ed.name, password: ed.password })
    const body = { ...changes }
    if (!creating && ed.password) body.password = ed.password
    const res = body.every || Object.keys(body.tables).length || Object.keys(body.columns).length || body.password ? await api.changeAccount(who, body) : await api.people()
    accounts.value = res.accounts
    panel.value.close()
    toast(creating ? `Created ${who}.` : `Changed ${who}.`, 'done')
  } catch (e) {
    ed.errors = { ...e.fields }
    if (!Object.keys(e.fields || {}).length) ed.errors.form = e.message
  }
}

async function remove() {
  const who = ed.account.name
  const ok = await confirm.value.ask(`Remove ${who}?`, `The account ${who} is removed from the database server, with its rights here. People using it can't log in any more.`, 'Remove')
  if (!ok) return
  try {
    accounts.value = (await api.dropAccount(who)).accounts
    panel.value.close()
    toast(`Removed ${who}.`, 'done')
  } catch (e) {
    ed.errors = { form: e.message }
  }
}

function makePassword() {
  ed.password = newPassword()
}
</script>

<template>
  <NotFound v-if="!state.schema?.people" title="No People page" detail="Only database accounts that may create accounts see who can do what." />
  <div v-else>
    <PageHeader title="People">
      Who can do what in this database, from its own accounts and rights.
      <template #actions>
        <button type="button" class="button button-sm bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600 flex flex-items-center flex-gap-4 padding-x-12" @click="edit(null)">
          <Icon name="plus" :size="16" /> New account
        </button>
      </template>
    </PageHeader>
    <div v-if="error" class="bg-red-light-1 text-red-dark-1 border border-subtle rounded-8 padding-x-16 padding-y-12 text-body-2">{{ error }}</div>
    <div v-else-if="!accounts" aria-busy="true" inert>
      <h2 class="text-body-1 font-weight-700 text-primary margin-bottom-12">Accounts</h2>
      <div class="skeleton bg-raised border border-subtle rounded-8">
        <div v-for="i in 4" :key="i" class="padding-x-16 padding-y-12" :class="{ 'border-top border-subtle': i > 1 }">
          <div class="font-weight-600 margin-bottom-4"><span>account_name</span></div>
          <div class="text-body-2"><span>Can view, add and edit some tables</span></div>
        </div>
      </div>
    </div>
    <template v-else>
      <template v-for="[title, list, note] in [['Accounts', people, 'People who log in.'], ['Groups', groups, 'Accounts can get the rights of a group. Nobody logs in as one; groups are changed in the database.']]" :key="title">
        <section v-if="list.length" class="margin-bottom-24">
          <h2 class="text-body-1 font-weight-700 text-primary margin-bottom-4">{{ title }} <span class="text-muted font-weight-500">{{ list.length }}</span></h2>
          <p class="text-body-3 text-muted margin-bottom-12">{{ note }}</p>
          <div class="bg-raised border border-subtle rounded-8">
            <div v-for="(a, i) in list" :key="a.name" class="flex flex-gap-16 padding-x-16 padding-y-12" :class="i ? 'border-top border-subtle' : ''" data-account>
              <div class="grow-1 min-width-0">
                <div class="flex flex-items-center flex-wrap flex-gap-8 margin-bottom-4">
                  <span class="font-weight-600 text-primary" data-mono>{{ a.name }}</span>
                  <span v-if="a.superuser" class="text-body-4 font-weight-600 bg-red-light-1 text-red-dark-1 rounded-4 padding-x-8">Superuser</span>
                  <span v-else-if="a.manages" class="text-body-4 font-weight-600 bg-primary-light-1 text-primary-1 rounded-4 padding-x-8">Manages accounts</span>
                  <span v-if="a.name === me" class="text-body-4 font-weight-600 bg-surface text-secondary rounded-4 padding-x-8">You</span>
                </div>
                <ul class="ul-unstyled margin-0 text-body-2 text-secondary">
                  <li v-for="line in rightsLines(a, labelOf, labelOfColumn, tables.map((t) => t.name))" :key="line">{{ line }}</li>
                </ul>
                <ul v-if="a.elsewhere.length" class="ul-unstyled margin-0 margin-top-4 text-body-3 text-muted">
                  <li v-for="e in a.elsewhere" :key="e">{{ e }} <span class="text-body-4">(set elsewhere)</span></li>
                </ul>
              </div>
              <button v-if="editable(a, me)" type="button" class="a bg-transparent border-none padding-0 cursor-pointer text-body-2 shrink-0 align-start" :aria-label="'Change ' + a.name" @click="edit(a)">Change</button>
            </div>
          </div>
        </section>
      </template>
    </template>

    <SidePanel ref="panel" :title="ed.account ? `Change ${ed.account.name}` : 'New account'" @submit="save">
      <div v-if="ed.errors.form" class="bg-red-light-1 text-red-dark-1 rounded-8 padding-x-12 padding-y-8 text-body-3" role="alert">{{ ed.errors.form }}</div>
      <div v-if="!ed.account">
        <label for="acct-name" class="block text-body-3 font-weight-600 text-primary margin-bottom-4">Name</label>
        <input id="acct-name" v-model.trim="ed.name" class="field field-sm" autocapitalize="off" spellcheck="false" placeholder="ana" :aria-invalid="ed.errors.name ? 'true' : null">
        <span v-if="ed.errors.name" class="error-message">{{ ed.errors.name }}</span>
        <span v-else class="block text-body-4 text-muted margin-top-4">Lowercase letters, digits and _.</span>
      </div>
      <div>
        <label for="acct-pass" class="block text-body-3 font-weight-600 text-primary margin-bottom-4">{{ ed.account ? 'New password' : 'Password' }}</label>
        <div class="flex flex-gap-8">
          <input id="acct-pass" v-model="ed.password" class="field field-sm grow-1" autocomplete="new-password" data-mono :placeholder="ed.account ? 'Leave empty to keep it' : 'At least 8 characters'" :aria-invalid="ed.errors.password ? 'true' : null">
          <button type="button" class="button button-sm bg-raised border-subtle text-primary hover-bg-surface shrink-0" @click="makePassword">Make one</button>
        </div>
        <span v-if="ed.errors.password" class="error-message">{{ ed.errors.password }}</span>
        <span v-else-if="ed.password" class="block text-body-4 text-muted margin-top-4">Shown so you can pass it on; it isn't kept anywhere but the database.</span>
      </div>
      <div v-if="ed.draft">
        <div class="text-body-3 font-weight-600 text-primary margin-bottom-4">Rights</div>
        <div class="border border-subtle rounded-8">
          <div class="flex flex-items-center flex-wrap flex-gap-12 padding-x-12 padding-y-8 bg-surface border-bottom border-subtle" style="border-radius: 8px 8px 0 0">
            <span class="grow-1 min-width-0">
              <span class="block text-body-2 font-weight-600 text-primary">Every table</span>
              <span class="block text-body-4 text-muted">Those made later too</span>
            </span>
            <label v-for="[key, word] in VERBS" :key="key" class="check-fill text-body-3">
              <input type="checkbox" :checked="ed.draft.every[key]" :aria-label="`${word} every table`" @change="toggle(null, key, $event.target.checked)">
              <i></i>
              <span class="margin-left-4">{{ word }}</span>
            </label>
          </div>
          <div v-for="(t, i) in tables" :key="t.name" class="padding-x-12 padding-y-8" :class="i ? 'border-top border-subtle' : ''">
            <div class="flex flex-items-center flex-wrap flex-gap-12">
              <span class="grow-1 text-body-2 text-primary min-width-0 text-ellipsis">{{ t.label }}</span>
              <label v-for="[key, word] in VERBS" :key="key" class="check-fill text-body-3">
                <input type="checkbox" :checked="ed.draft.tables[t.name][key] || fromEvery(key)" :disabled="fromEvery(key)" :aria-label="`${word} ${t.label}`" @change="toggle(t.name, key, $event.target.checked)">
                <i></i>
                <span class="margin-left-4">{{ word }}</span>
              </label>
            </div>
            <details v-if="!ed.draft.tables[t.name].view || !ed.draft.tables[t.name].edit" :open="ed.open[t.name]" class="margin-top-4" @toggle="ed.open[t.name] = $event.target.open">
              <summary class="text-body-4 text-muted cursor-pointer">Only some columns</summary>
              <div class="flex flex-column flex-gap-4 padding-top-4 padding-left-12">
                <div v-for="c in t.columns" :key="c.name" class="flex flex-items-center flex-gap-12">
                  <span class="grow-1 text-body-3 text-secondary">{{ c.label }}</span>
                  <label v-for="[key, word] in VERBS.slice(0, 3)" :key="key" class="check-fill text-body-4" :class="ed.draft.tables[t.name][key] ? 'text-muted' : ''">
                    <input type="checkbox" v-model="ed.draft.columns[t.name][c.name][key]" :disabled="ed.draft.tables[t.name][key]" :aria-label="`${word} ${c.label} in ${t.label}`">
                    <i></i>
                    <span class="margin-left-4">{{ word }}</span>
                  </label>
                </div>
              </div>
            </details>
          </div>
        </div>
      </div>
      <button v-if="ed.account" type="button" class="a bg-transparent border-none padding-0 cursor-pointer text-body-3 text-red-dark-1 align-start" @click="remove">Remove this account</button>
      <template #actions>
        <button type="button" class="button grow-1 bg-raised border-subtle text-primary hover-bg-surface" @click="panel.close()">Cancel</button>
        <button type="submit" class="button grow-1 bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600">{{ ed.account ? 'Save' : 'Create' }}</button>
      </template>
    </SidePanel>

    <ConfirmDialog ref="confirm" />
  </div>
</template>
