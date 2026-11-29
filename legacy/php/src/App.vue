<template>
  <div id="app">
    <nav class="navbar">
      <span class="app-name">{{ appName }}</span>

      <template v-if="schema">
        <!-- Tabs: desktop only, ≤ 6 tables -->
        <div v-if="tableCount <= 6" class="nav-tabs">
          <router-link
            v-for="(def, name) in schema"
            :key="name"
            :to="`/table/${name}`"
            class="nav-tab"
            :class="{ active: $route.params.name === name }"
          >{{ def.label || name }}</router-link>
        </div>

        <!-- Dropdown: always when > 6, mobile-only when ≤ 6 -->
        <div
          class="nav-dropdown"
          :class="{ 'mobile-only': tableCount <= 6 }"
          ref="dropdownRef"
        >
          <button @click="navOpen = !navOpen" class="nav-dropdown-btn">
            {{ currentTableLabel }} ▾
          </button>
          <div v-if="navOpen" class="nav-dropdown-menu">
            <router-link
              v-for="(def, name) in schema"
              :key="name"
              :to="`/table/${name}`"
              class="nav-dropdown-item"
              :class="{ active: $route.params.name === name }"
              @click="navOpen = false"
            >{{ def.label || name }}</router-link>
          </div>
        </div>
      </template>

      <span v-else-if="!schemaError" class="nav-loading">Loading…</span>

      <button class="btn-logout">Logout</button>
    </nav>

    <div v-if="schemaError" class="schema-error">{{ schemaError }}</div>

    <main v-if="schema">
      <router-view :schema="schema" />
    </main>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import { call } from './api.js'

const route       = useRoute()
const schema      = ref(null)
const schemaError = ref(null)
const appName     = ref('Universal Admin')
const navOpen     = ref(false)
const dropdownRef = ref(null)

const tableCount = computed(() =>
  schema.value ? Object.keys(schema.value).length : 0
)

const currentTableLabel = computed(() => {
  const name = route.params.name
  if (!name || !schema.value) return 'Tables'
  return schema.value[name]?.label || name
})

onMounted(async () => {
  try {
    const res     = await call('schema')
    schema.value  = res.data
    appName.value = res.app_name || 'Universal Admin'
  } catch (e) {
    schemaError.value = e.message
  }
  document.addEventListener('click', handleClickOutside)
})

onUnmounted(() => {
  document.removeEventListener('click', handleClickOutside)
})

function handleClickOutside(e) {
  if (dropdownRef.value && !dropdownRef.value.contains(e.target)) {
    navOpen.value = false
  }
}
</script>

<style>
*, *::before, *::after { box-sizing: border-box; margin: 0; padding: 0; }
body { font-family: system-ui, -apple-system, sans-serif; font-size: 14px; color: #1a1a2e; }

#app { display: flex; flex-direction: column; min-height: 100vh; }

/* ── Navbar ── */
.navbar {
  display: flex;
  align-items: center;
  gap: 2px;
  height: 48px;
  padding: 0 20px;
  background: #1e1e2e;
  color: #cdd6f4;
  flex-shrink: 0;
  position: sticky;
  top: 0;
  z-index: 100;
}

.app-name {
  font-size: 13px;
  font-weight: 700;
  color: #89b4fa;
  letter-spacing: 0.02em;
  margin-right: 12px;
  white-space: nowrap;
  flex-shrink: 0;
}

/* Tabs */
.nav-tabs {
  display: flex;
  align-items: center;
  gap: 2px;
  flex: 1;
  overflow: hidden;
}

.nav-tab {
  padding: 6px 12px;
  border-radius: 5px;
  font-size: 13px;
  color: #a6adc8;
  text-decoration: none;
  white-space: nowrap;
  line-height: 1;
}
.nav-tab:hover  { background: #313244; color: #cdd6f4; }
.nav-tab.active { background: #313244; color: #89b4fa; }

/* Dropdown */
.nav-dropdown { position: relative; flex: 1; }
.nav-dropdown.mobile-only { display: none; }

.nav-dropdown-btn {
  padding: 6px 12px;
  border-radius: 5px;
  background: #313244;
  border: none;
  color: #cdd6f4;
  font-size: 13px;
  cursor: pointer;
  white-space: nowrap;
  line-height: 1;
}
.nav-dropdown-btn:hover { background: #45475a; }

.nav-dropdown-menu {
  position: absolute;
  top: calc(100% + 8px);
  left: 0;
  min-width: 180px;
  background: #1e1e2e;
  border: 1px solid #313244;
  border-radius: 6px;
  padding: 4px 0;
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.35);
  z-index: 200;
}

.nav-dropdown-item {
  display: block;
  padding: 8px 14px;
  font-size: 13px;
  color: #cdd6f4;
  text-decoration: none;
  white-space: nowrap;
}
.nav-dropdown-item:hover  { background: #313244; }
.nav-dropdown-item.active { color: #89b4fa; background: #2d2d44; }

/* Logout */
.btn-logout {
  margin-left: auto;
  flex-shrink: 0;
  padding: 5px 12px;
  border-radius: 5px;
  background: transparent;
  border: 1px solid #45475a;
  color: #a6adc8;
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  line-height: 1;
}
.btn-logout:hover { background: #313244; color: #cdd6f4; }

.nav-loading   { flex: 1; font-size: 12px; color: #6c7086; padding: 0 8px; }
.schema-error  { padding: 10px 20px; color: #f38ba8; font-size: 13px; background: #1e1e2e; border-bottom: 1px solid #313244; }

/* Main */
main { flex: 1; overflow-y: auto; padding: 28px 32px; background: #f5f5f9; }

/* Mobile */
@media (max-width: 640px) {
  .nav-tabs { display: none; }
  .nav-dropdown.mobile-only { display: block; }
  main { padding: 16px; }
}

/* ── Shared utility classes used by child components ── */
.btn {
  display: inline-flex;
  align-items: center;
  padding: 7px 14px;
  border-radius: 5px;
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  border: 1px solid transparent;
  text-decoration: none;
  line-height: 1;
}
.btn-primary         { background: #3b82f6; color: #fff; border-color: #3b82f6; }
.btn-primary:hover   { background: #2563eb; border-color: #2563eb; }
.btn-secondary       { background: #fff; color: #4b5563; border-color: #d1d5db; }
.btn-secondary:hover { background: #f9fafb; }
.btn-danger          { background: #fff; color: #ef4444; border-color: #fca5a5; }
.btn-danger:hover    { background: #fef2f2; }
.btn:disabled        { opacity: 0.45; cursor: not-allowed; }

.error-box {
  padding: 10px 14px;
  background: #fef2f2;
  border: 1px solid #fca5a5;
  border-radius: 6px;
  color: #dc2626;
  font-size: 13px;
  margin-bottom: 14px;
}

.empty-state { color: #9ca3af; padding: 60px; text-align: center; font-size: 15px; }
</style>
