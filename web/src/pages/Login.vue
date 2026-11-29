<script setup>
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api.js'
import { state, loadSchema } from '../state.js'

const route = useRoute()
const router = useRouter()
const username = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    const res = await api.login(username.value, password.value)
    state.session.user = res.user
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
  <div class="flex flex-items-center flex-justify-center bg-base padding-16" style="min-height: 100dvh">
    <form class="bg-raised border border-subtle rounded-12 padding-32 padding-24-xs width-100" style="max-width: 380px" @submit.prevent="submit">
      <h1 class="h4 font-weight-700 text-primary margin-bottom-4">{{ state.session?.app_name }}</h1>
      <p class="text-body-2 text-secondary margin-bottom-24">Log in with your database account. What you see follows its rights in the database.</p>
      <label for="login-user" class="block text-body-3 font-weight-600 text-primary margin-bottom-4">Username</label>
      <input id="login-user" v-model="username" class="field margin-bottom-16" autocomplete="username" autofocus required>
      <label for="login-pass" class="block text-body-3 font-weight-600 text-primary margin-bottom-4">Password</label>
      <input id="login-pass" v-model="password" class="field" type="password" autocomplete="current-password" required :aria-invalid="error ? 'true' : null" aria-describedby="login-error">
      <span id="login-error" class="error-message" v-if="error">{{ error }}</span>
      <button type="submit" class="button width-100 margin-top-24 bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600" :disabled="busy">
        {{ busy ? 'Logging in...' : 'Log in' }}
      </button>
    </form>
  </div>
</template>
