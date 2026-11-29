<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api.js'
import { state, table, column } from '../state.js'
import { rightsLines } from '../people.js'
import PageHeader from '../components/PageHeader.vue'
import NotFound from './NotFound.vue'

// Who can do what in this database, read from its own accounts and rights.
// Rights this page can't put as view, add, edit or delete (from a group,
// row rules) are listed as set elsewhere.
const accounts = ref(null)
const error = ref('')

onMounted(async () => {
  if (!state.schema?.people) return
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
</script>

<template>
  <NotFound v-if="!state.schema?.people" title="No People page" detail="Only database accounts that may create accounts see who can do what." />
  <div v-else>
    <PageHeader title="People">Who can do what in this database, from its own accounts and rights. Change them in the database; this page reads them.</PageHeader>
    <div v-if="error" class="bg-red-light-1 text-red-dark-1 border border-subtle rounded-8 padding-x-16 padding-y-12 text-body-2">{{ error }}</div>
    <p v-else-if="!accounts" class="text-body-2 text-muted">Loading...</p>
    <template v-else>
      <template v-for="[title, list, note] in [['Accounts', people, 'People who log in.'], ['Groups', groups, 'Accounts can get the rights of a group. Nobody logs in as one.']]" :key="title">
        <section v-if="list.length" class="margin-bottom-24">
          <h2 class="text-body-1 font-weight-700 text-primary margin-bottom-4">{{ title }} <span class="text-muted font-weight-500">{{ list.length }}</span></h2>
          <p class="text-body-3 text-muted margin-bottom-12">{{ note }}</p>
          <div class="bg-raised border border-subtle rounded-8">
            <div v-for="(a, i) in list" :key="a.name" class="padding-x-16 padding-y-12" :class="i ? 'border-top border-subtle' : ''" data-account>
              <div class="flex flex-items-center flex-wrap flex-gap-8 margin-bottom-4">
                <span class="font-weight-600 text-primary" data-mono>{{ a.name }}</span>
                <span v-if="a.superuser" class="text-body-4 font-weight-600 bg-red-light-1 text-red-dark-1 rounded-4 padding-x-8">Superuser</span>
                <span v-else-if="a.manages" class="text-body-4 font-weight-600 bg-primary-light-1 text-primary-1 rounded-4 padding-x-8">Manages accounts</span>
                <span v-if="a.name === state.session?.user" class="text-body-4 text-muted">you</span>
              </div>
              <ul class="ul-unstyled margin-0 text-body-2 text-secondary">
                <li v-for="line in rightsLines(a, labelOf, labelOfColumn)" :key="line">{{ line }}</li>
              </ul>
              <ul v-if="a.elsewhere.length" class="ul-unstyled margin-0 margin-top-4 text-body-3 text-muted">
                <li v-for="e in a.elsewhere" :key="e">{{ e }} <span class="text-body-4">(set elsewhere)</span></li>
              </ul>
            </div>
          </div>
        </section>
      </template>
    </template>
  </div>
</template>
