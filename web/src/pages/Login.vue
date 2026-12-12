<script setup>
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api.js'
import Icon from '../components/Icon.vue'
import { state, loadSchema, picking, databaseHref } from '../state.js'
import { driverName } from '../format.js'

const route = useRoute()
const router = useRouter()
// The page asks only for what the config's connect URL leaves out.
const asks = computed(() => state.session?.asks || ['username', 'password'])
// The config's servers, when it lists them: the server is picked, not typed.
const servers = computed(() => state.session?.servers || [])
// The database types to pick from, when the page asks for one, each with
// the port its servers usually listen on (the hint under the server box).
const systems = [
  { value: 'postgres', label: 'PostgreSQL', port: 5432 },
  { value: 'mysql', label: 'MySQL or MariaDB', port: 3306 },
  { value: 'sqlserver', label: 'SQL Server', port: 1433 },
  { value: 'sqlite', label: 'SQLite file' },
]
const system = ref('postgres')
// A SQLite file has no server and no account: one box for its path.
const file = computed(() => asks.value.includes('system') && system.value === 'sqlite')
const serverHint = computed(() => `localhost or db.internal:${systems.find((s) => s.value === system.value)?.port}`)
const server = ref(state.session?.servers?.[0]?.name || '')
const username = ref('')
const password = ref('')
const showPassword = ref(false) // the eye button: to check what was typed
const error = ref('')
const busy = ref(false)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    const body = { password: password.value }
    if (asks.value.includes('system')) body.system = system.value
    if (asks.value.includes('server')) body.server = server.value
    if (asks.value.includes('username') && !file.value) body.username = username.value
    const res = await api.login(body)
    state.session.user = res.user
    // What's only told once logged in (the version, for the sidebar).
    Object.assign(state.session, await api.session().catch(() => ({})))
    // A SQLite file is its one database: straight in, no picker.
    if (file.value) return window.location.assign(databaseHref(server.value.split(/[\\/]/).pop().replace(/\.[^.]*$/, '')))
    if (picking()) return router.replace('/')
    await loadSchema()
    const next = typeof route.query.next === 'string' && route.query.next.startsWith('/') ? route.query.next : '/'
    router.replace(next)
  } catch (e) {
    error.value = e.message
    password.value = ''
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="flex flex-column flex-items-center flex-justify-center bg-base padding-16 min-height-100v">
    <form class="bg-raised border border-subtle rounded-12 padding-32 padding-24-xs width-100" style="max-width: 380px" @submit.prevent="submit">
      <h1 class="h4 font-weight-700 text-primary margin-bottom-4">{{ state.session?.app_name }}</h1>
      <p class="text-body-2 text-secondary margin-bottom-24">{{ file ? 'Open a SQLite file on this computer.' : 'Log in with your database account. What you see follows its rights in the database.' }}</p>
      <template v-if="asks.includes('system')">
        <label for="login-system" class="block text-body-3 font-weight-600 text-primary margin-bottom-4">Type</label>
        <select id="login-system" v-model="system" class="field margin-bottom-16">
          <option v-for="s in systems" :key="s.value" :value="s.value">{{ s.label }}</option>
        </select>
      </template>
      <template v-if="asks.includes('server') && servers.length">
        <label for="login-server" class="block text-body-3 font-weight-600 text-primary margin-bottom-4">Server</label>
        <select id="login-server" v-model="server" class="field margin-bottom-16" required>
          <option v-for="s in servers" :key="s.name" :value="s.name">{{ s.name }} ({{ driverName[s.driver] }})</option>
        </select>
      </template>
      <template v-else-if="file">
        <label for="login-server" class="block text-body-3 font-weight-600 text-primary margin-bottom-4">File</label>
        <input id="login-server" v-model="server" class="field" placeholder="./shop.db or /home/you/app.db" autocapitalize="off" spellcheck="false" required :aria-invalid="error ? 'true' : null" aria-describedby="login-error">
      </template>
      <template v-else-if="asks.includes('server')">
        <label for="login-server" class="block text-body-3 font-weight-600 text-primary margin-bottom-4">{{ asks.includes('system') ? 'Address' : 'Server' }}</label>
        <input id="login-server" v-model="server" class="field margin-bottom-16" :placeholder="serverHint" autocapitalize="off" spellcheck="false" autofocus required>
      </template>
      <template v-if="asks.includes('username') && !file">
        <label for="login-user" class="block text-body-3 font-weight-600 text-primary margin-bottom-4">Username</label>
        <input id="login-user" v-model="username" class="field margin-bottom-16" autocomplete="username" autocapitalize="off" :autofocus="!asks.includes('server')" required>
      </template>
      <template v-if="!file">
      <label for="login-pass" class="block text-body-3 font-weight-600 text-primary margin-bottom-4">Password</label>
      <div class="relative">
        <input id="login-pass" v-model="password" class="field" style="padding-right: 44px" :type="showPassword ? 'text' : 'password'" autocomplete="current-password" :autofocus="asks.length === 1" required :aria-invalid="error ? 'true' : null" aria-describedby="login-error">
        <button type="button" class="absolute top-0 bottom-0 right-0 inline-flex flex-items-center flex-justify-center bg-transparent border-none cursor-pointer text-muted hover-text-primary" style="width: 44px" :aria-label="showPassword ? 'Hide the password' : 'Show the password'" :aria-pressed="showPassword ? 'true' : 'false'" @click="showPassword = !showPassword">
          <Icon :name="showPassword ? 'eye-off' : 'eye'" :size="18" />
        </button>
      </div>
      </template>
      <span id="login-error" class="error-message" v-if="error">{{ error }}</span>
      <button type="submit" class="button width-100 margin-top-24 bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600" :disabled="busy">
        {{ file ? (busy ? 'Opening...' : 'Open') : busy ? 'Logging in...' : 'Log in' }}
      </button>
    </form>
    <!-- Whatever the admin is called, a quiet word on what it runs on. -->
    <a href="https://universaladmin.dev/" target="_blank" rel="noopener" class="a a-color-reset text-body-3 text-muted hover-text-primary margin-top-16">Universal Admin</a>
  </div>
</template>
