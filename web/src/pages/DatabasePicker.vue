<script setup>
import { onMounted, ref } from 'vue'
import { api } from '../api.js'
import { state, databaseHref } from '../state.js'
import Icon from '../components/Icon.vue'

// Right after logging in, when the config names no database: the databases
// the account may open, always shown, even when there is only one (naming
// the database in connect is how to skip the picker). Each lives under its
// own path (/shop/), so opening one is a full page load with that path as
// the app's base.
const databases = ref(null)
const error = ref('')

onMounted(async () => {
  try {
    const res = await api.databases()
    databases.value = res.databases
  } catch (e) {
    error.value = e.message
  }
})
</script>

<template>
  <div class="flex flex-items-center flex-justify-center bg-base padding-16" style="min-height: 100dvh">
    <div class="bg-raised border border-subtle rounded-12 padding-32 padding-24-xs width-100" style="max-width: 420px">
      <h1 class="h4 font-weight-700 text-primary margin-bottom-4">{{ state.session?.app_name }}</h1>
      <p class="text-body-2 text-secondary margin-bottom-20">Pick a database. You see the ones your account may open.</p>
      <p v-if="error" class="error-message" role="alert">{{ error }}</p>
      <div v-else-if="!databases" class="skeleton flex flex-column flex-gap-4" aria-busy="true" inert>
        <div v-for="i in 3" :key="i" class="flex flex-items-center flex-gap-12 padding-x-12 padding-y-12 rounded-8 border border-subtle"><span class="size-16px"></span><span>database_name</span></div>
      </div>
      <p v-else-if="!databases.length" class="text-body-2 text-secondary">Your account can't open any database here.</p>
      <nav v-else aria-label="Databases" class="flex flex-column flex-gap-4">
        <a
          v-for="d in databases"
          :key="d.name"
          :href="databaseHref(d.name)"
          class="a a-color-reset flex flex-items-center flex-gap-12 padding-x-12 padding-y-12 rounded-8 border border-subtle hover-bg-surface text-primary"
        >
          <Icon name="database" :size="18" class="shrink-0 text-muted" />
          <span class="grow-1 min-width-0">
            <span class="block font-weight-600 text-nowrap text-ellipsis">{{ d.label }}</span>
            <span v-if="d.label !== d.name" class="block text-body-3 text-muted text-nowrap text-ellipsis">{{ d.name }}</span>
          </span>
          <Icon name="right" :size="16" class="shrink-0 text-muted" />
        </a>
      </nav>
    </div>
  </div>
</template>
