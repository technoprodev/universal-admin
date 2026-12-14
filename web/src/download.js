import { reactive } from 'vue'
import { save } from './api.js'
import { toast } from './state.js'

// Downloads go one at a time, and say so while the server prepares them: a
// big table can take a minute, and with nothing on screen people press
// again and get the same file three times. The message stays up, counting
// the seconds, until the file is saved; a second download asked for
// meanwhile is turned away with a word instead of starting.
export const downloading = reactive({ name: '', since: 0 })

export async function download(name, fetchFile) {
  if (downloading.name) return toast(`Still preparing ${downloading.name}. It downloads by itself when it's ready.`)
  downloading.name = name
  downloading.since = Date.now()
  toast(`Preparing ${name}`, 'busy')
  try {
    save(await fetchFile(), name)
    toast(`Downloaded ${name}.`, 'done')
  } catch (e) {
    toast(e.message, 'error')
  } finally {
    downloading.name = ''
  }
}
