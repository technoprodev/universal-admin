// A tap outside an open popover (the menu sheet on a phone, a list's menus)
// closes it as the finger goes down, and the same tap's click would then
// land on whatever was behind it: a row opens, a link follows. That click is
// swallowed, so a tap on the backdrop only closes. Taps inside the popover,
// and on the button that toggles it, are left alone. Only popovers a tap
// outside closes count: a manual one (the toast) stays open through taps,
// so nothing behind it needs guarding, and counting it swallowed every tap
// on the page for as long as a toast showed.
export function stopTapThrough(doc = document) {
  let swallowUntil = 0
  doc.addEventListener(
    'pointerdown',
    (e) => {
      const open = [...doc.querySelectorAll('[popover]:not([popover="manual"])')].filter((p) => p.matches(':popover-open'))
      const outside = open.some((p) => !p.contains(e.target)) && !e.target.closest?.('[popovertarget]')
      swallowUntil = outside ? Date.now() + 700 : 0
    },
    true,
  )
  doc.addEventListener(
    'click',
    (e) => {
      if (Date.now() >= swallowUntil) return
      swallowUntil = 0
      e.preventDefault()
      e.stopPropagation()
    },
    true,
  )
}
