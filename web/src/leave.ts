/** Fades a popup out before React takes it away; CSS alone cannot animate what is gone. */
export async function leave(el: HTMLElement | null) {
  if (!el?.animate || matchMedia('(prefers-reduced-motion: reduce)').matches) return
  await el.animate([{ opacity: 0, translate: '2rem 0' }], { duration: 180, easing: 'ease-in', fill: 'forwards' }).finished.catch(() => {})
}
