<script setup>
import { ref } from 'vue'
import { api } from '../api.js'
import { toast } from '../state.js'
import Icon from './Icon.vue'

// A binary column: its size, a download, and (where it may change) upload
// or empty. A file goes up on its own, straight away, so it needs the row
// to exist first.
const props = defineProps({
  table: { type: String, required: true },
  column: { type: Object, required: true },
  rowId: null, // null on a new row
  modelValue: null, // "(1234 bytes)" or null
  id: String,
})
const emit = defineEmits(['changed'])
const input = ref(null)
const busy = ref(false)

const href = () => `api/tables/${encodeURIComponent(props.table)}/rows/${encodeURIComponent(props.rowId)}/files/${encodeURIComponent(props.column.name)}`
const size = () => {
  const n = Number(/\((\d+) bytes\)/.exec(props.modelValue || '')?.[1])
  if (!n) return ''
  return n < 1024 ? `${n} bytes` : n < 1024 * 1024 ? `${(n / 1024).toFixed(0)} KB` : `${(n / 1024 / 1024).toFixed(1)} MB`
}

async function put(data) {
  busy.value = true
  try {
    const row = await api.setFile(props.table, props.rowId, props.column.name, data)
    emit('changed', row.values[props.column.name] ?? null)
    toast(data === null ? 'File removed.' : 'File saved.', 'done')
  } catch (e) {
    toast(e.message, 'error')
  } finally {
    busy.value = false
  }
}

async function upload(e) {
  const f = e.target.files?.[0]
  e.target.value = ''
  if (!f) return
  if (f.size > 16 * 1024 * 1024) return toast('That file is over 16 MB.', 'error')
  const bytes = new Uint8Array(await f.arrayBuffer())
  let bin = ''
  for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
  put(btoa(bin))
}
</script>

<template>
  <div :id="id" class="flex flex-items-center flex-wrap flex-gap-12 padding-y-8 text-body-2">
    <template v-if="rowId === null">
      <span class="text-muted">Add the file after creating the row.</span>
    </template>
    <template v-else>
      <span :class="modelValue ? 'text-primary' : 'text-muted'">{{ modelValue ? 'A file, ' + size() : 'No file' }}</span>
      <a v-if="modelValue" :href="href()" class="a inline-flex flex-items-center flex-gap-4"><Icon name="download" :size="14" /> Download</a>
      <template v-if="!column.readonly">
        <button type="button" class="a bg-transparent border-none padding-0 cursor-pointer inline-flex flex-items-center flex-gap-4 text-body-2" :disabled="busy" @click="input.click()">
          <Icon name="upload" :size="14" /> {{ modelValue ? 'Replace' : 'Upload' }}
        </button>
        <button v-if="modelValue && column.nullable" type="button" class="a a-color-reset bg-transparent border-none padding-0 cursor-pointer text-body-2 text-red-dark-1" :disabled="busy" @click="put(null)">Remove</button>
        <input ref="input" type="file" hidden @change="upload">
      </template>
    </template>
  </div>
</template>
