<script setup>
import { ref } from 'vue'
import SidePanel from './SidePanel.vue'
import { theme } from '../theme.js'
import { appearance, resetAppearance } from '../appearance.js'

// The Appearance panel: every choice applies at once and is kept in this
// browser, so there is nothing to save.
const panel = ref(null)
defineExpose({ open: () => panel.value.open() })

const choices = [
  ['Theme', null, [['system', 'Device'], ['light', 'Light'], ['dark', 'Dark'], ['midnight', 'Midnight']]],
  ['Text size', 'text', [['normal', 'Normal'], ['large', 'Large']]],
  ['Rows in lists', 'density', [['compact', 'Compact'], ['comfortable', 'Comfortable']]],
  ['Reading pages', 'width', [['centred', 'Centred'], ['full', 'Full width']]],
  ['Sidebar', 'sidebar', [['plain', 'Plain'], ['navy', 'Navy']]],
  ['Cards', 'cards', [['outlined', 'Outlined'], ['raised', 'Raised'], ['flat', 'Flat']]],
]
// The three looks for cards, each setting the switches below it in one go.
// When the switches match none of them (picked one by one), none is lit.
const looks = {
  outlined: { border: true, shadow: false, cardFill: true, pageFill: false },
  raised: { border: false, shadow: true, cardFill: true, pageFill: false },
  flat: { border: false, shadow: false, cardFill: false, pageFill: false },
}
const look = () => Object.keys(looks).find((name) => Object.entries(looks[name]).every(([k, v]) => appearance[k] === v)) ?? null
const switches = [
  ['border', 'Card border'],
  ['shadow', 'Card shadow'],
  ['rounded', 'Rounded corners'],
  ['cardFill', 'Filled cards'],
  ['pageFill', 'Filled layout'],
  ['stripes', 'Striped rows'],
]
const value = (key) => (key === 'cards' ? look() : key ? appearance[key] : theme.value)
function pick(key, v) {
  if (key === 'cards') Object.assign(appearance, looks[v])
  else if (key) appearance[key] = v
  else theme.value = v
}
function reset() {
  resetAppearance()
  theme.value = 'system'
}
</script>

<template>
  <SidePanel ref="panel" title="Appearance" @submit="panel.close()">
    <p class="text-body-2 text-muted">Applies at once, kept in this browser only.</p>
    <!-- Reading pages only changes anything on a wide screen: a phone is
         always full width, so it isn't offered there (the choice is kept). -->
    <div v-for="[label, key, options] in choices" :key="label" :class="key === 'width' ? 'hidden-sm' : null">
      <div class="text-body-2 font-weight-600 text-primary margin-bottom-8">{{ label }}</div>
      <div class="flex flex-wrap flex-gap-4" role="radiogroup" :aria-label="label">
        <button
          v-for="[v, text] in options"
          :key="v"
          type="button"
          role="radio"
          :aria-checked="value(key) === v"
          class="button button-sm padding-x-12"
          :class="value(key) === v ? 'bg-primary-1 border-primary-1 text-white' : 'bg-raised border-subtle text-primary hover-bg-surface'"
          @click="pick(key, v)"
        >
          {{ text }}
        </button>
      </div>
    </div>
    <div>
      <div class="text-body-2 font-weight-600 text-primary margin-bottom-8">Cards and lists</div>
      <label v-for="[key, text] in switches" :key="key" class="flex flex-items-center flex-gap-8 padding-y-4 text-body-2 text-primary cursor-pointer">
        <input v-model="appearance[key]" type="checkbox">
        {{ text }}
      </label>
    </div>
    <template #actions>
      <button type="button" class="button grow-1 bg-raised border-subtle text-primary hover-bg-surface" @click="reset">Reset</button>
      <button type="submit" class="button grow-1 bg-primary-1 border-primary-1 text-white hover-bg-primary-2 hover-border-primary-2 font-weight-600">Done</button>
    </template>
  </SidePanel>
</template>
