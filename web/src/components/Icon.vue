<script setup>
// A small set of line icons drawn inline, so the binary needs no icon font
// or CDN. Each is a 24x24 stroke drawing.
defineProps({ name: { type: String, required: true }, size: { type: Number, default: 20 } })

const paths = {
  menu: ['M4 6h16', 'M4 12h16', 'M4 18h16'],
  more: ['M5 12h.01', 'M12 12h.01', 'M19 12h.01'],
  upload: ['M12 20V8', 'M7 13l5-5 5 5', 'M5 4h14'],
  search: ['M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14z', 'M20 20l-4-4'],
  close: ['M18 6L6 18', 'M6 6l12 12'],
  plus: ['M12 5v14', 'M5 12h14'],
  filter: ['M4 6h16', 'M7 12h10', 'M10 18h4'],
  sort: ['M7 4v16', 'M4 17l3 3 3-3', 'M17 20V4', 'M14 7l3-3 3 3'],
  left: ['M15 18l-6-6 6-6'],
  right: ['M9 18l6-6-6-6'],
  up: ['M6 15l6-6 6 6'],
  down: ['M6 9l6 6 6-6'],
  edit: ['M4 20h4L19 9l-4-4L4 16z', 'M13 7l4 4'],
  trash: ['M4 7h16', 'M10 11v6', 'M14 11v6', 'M6 7l1 13h10l1-13', 'M9 7V4h6v3'],
  logout: ['M10 4H5v16h5', 'M15 16l4-4-4-4', 'M19 12H9'],
  table: ['M4 4h16v16H4z', 'M4 10h16', 'M10 10v10'],
  view: ['M12 3l9 5-9 5-9-5z', 'M3 13l9 5 9-5'],
  check: ['M5 12l5 5 9-10'],
  user: ['M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8z', 'M4 20c0-3.3 3.6-6 8-6s8 2.7 8 6'],
  eye: ['M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z', 'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z'],
  'eye-off': ['M3 3l18 18', 'M10.6 5.1A10.6 10.6 0 0 1 12 5c6.5 0 10 7 10 7a17.6 17.6 0 0 1-3.2 4.2', 'M6.6 6.6C3.9 8.4 2 12 2 12s3.5 7 10 7a9.7 9.7 0 0 0 5.4-1.6', 'M9.9 9.9a3 3 0 0 0 4.2 4.2'],
  columns: ['M4 4h16v16H4z', 'M10 4v16', 'M15 4v16'],
  info: ['M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18z', 'M12 11v5', 'M12 8h.01'],
  alert: ['M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18z', 'M12 7v6', 'M12 16h.01'],
  back: ['M19 12H5', 'M11 18l-6-6 6-6'],
  setup: ['M4 6h10', 'M18 6h2', 'M16 4v4', 'M4 12h4', 'M12 12h8', 'M10 10v4', 'M4 18h12', 'M20 18h0', 'M18 16v4'],
  calendar: ['M4 6h16v14H4z', 'M4 10h16', 'M9 3v4', 'M15 3v4'],
  clock: ['M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18z', 'M12 7v5l3 2'],
  copy: ['M9 9h11v11H9z', 'M5 15H4V4h11v1'],
  diagram: ['M3 4h7v5H3z', 'M14 15h7v5h-7z', 'M10 6.5h2a2 2 0 0 1 2 2v9'],
  spark: ['M12 3l1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8z', 'M19 15l.7 2 2 .7-2 .7-.7 2-.7-2-2-.7 2-.7z'],
  sun: ['M12 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8z', 'M12 2v2', 'M12 20v2', 'M4.9 4.9l1.4 1.4', 'M17.7 17.7l1.4 1.4', 'M2 12h2', 'M20 12h2', 'M4.9 19.1l1.4-1.4', 'M17.7 6.3l1.4-1.4'],
  moon: ['M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z'],
  midnight: ['M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z', 'M18 3v4', 'M16 5h4'],
  device: ['M4 5h16v11H4z', 'M9 20h6', 'M12 16v4'],
  people: ['M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8z', 'M2 21v-1a6 6 0 0 1 6-6h2a6 6 0 0 1 6 6v1', 'M16 3.1a4 4 0 0 1 0 7.8', 'M22 21v-1a6 6 0 0 0-4-5.7'],
  pin: ['M12 17v5', 'M9 3h6l-1 6 4 4v2H6v-2l4-4z'],
  terminal: ['M4 17l6-5-6-5', 'M12 19h8'],
  play: ['M7 5l12 7-12 7z'],
  download: ['M12 4v12', 'M7 11l5 5 5-5', 'M5 20h14'],
  database: ['M12 8c4.4 0 8-1.3 8-3s-3.6-3-8-3-8 1.3-8 3 3.6 3 8 3z', 'M4 5v14c0 1.7 3.6 3 8 3s8-1.3 8-3V5', 'M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3'],
}
</script>

<template>
  <!-- An icon keeps its size in a row: a long name beside it shrinks, not the icon. -->
  <svg :width="size" :height="size" style="flex-shrink: 0" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">
    <path v-for="d in paths[name]" :key="d" :d="d" />
  </svg>
</template>
