import { flushSync } from 'react-dom'
import { tabDirection, transitionKind } from './rules'

// The longest the old page is held while the new one fetches what it shows.
const patience = 400

// A card that was clicked and is to become the plate of the page it leads to.
let clicked: { card: HTMLElement; to: string } | undefined

export function fly(e: { currentTarget: HTMLElement; button: number; ctrlKey: boolean; metaKey: boolean; shiftKey: boolean }, to: string) {
  // Opened in another tab, nothing flies here.
  if (e.button === 0 && !e.ctrlKey && !e.metaKey && !e.shiftKey) clicked = { card: e.currentTarget, to }
}

/** Shows the new address with the browser's own view transition, where there is one. The looks are in index.css. */
export function turn(from: string, to: string, show: () => void) {
  const card = clicked?.to === to ? clicked.card : undefined
  clicked = undefined
  const kind = card && from !== to ? 'plate' : transitionKind(from, to)
  if (!kind || !document.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches) return show()
  const root = document.documentElement
  // The plate of one service flies between the list and its own page.
  const id = /^\/services\/(\d+)$/.exec(kind === 'plate' ? (to === '/' ? from : to) : '')?.[1]
  const name = () => {
    const plate = id && document.querySelector<HTMLElement>(`[data-plate="${id}"]`)
    if (plate) plate.style.viewTransitionName = 'plate'
    return plate
  }
  root.dataset.turn = kind
  // Down the list the new tab comes from below and the old one leaves upward; up the list, the other way.
  if (kind === 'tab') root.dataset.dir = String(tabDirection(from, to))
  const old = card ?? name()
  if (card) card.style.viewTransitionName = 'plate'
  const transition = document.startViewTransition(async () => {
    if (old) old.style.viewTransitionName = ''
    flushSync(show)
    // Moving to an empty page would look like a fault, so wait a little for its contents.
    const until = Date.now() + patience
    while (document.querySelector('main [data-loading]') && Date.now() < until) await new Promise((done) => setTimeout(done, 20))
    // The panel and the page are separate places, each entered from its top.
    if (kind === 'in' || kind === 'out' || to.startsWith('/services/') || to === '/events') window.scrollTo(0, 0)
    else if (id) document.querySelector(`[data-plate="${id}"]`)?.scrollIntoView({ block: 'nearest' })
    name()
  })
  // A transition the browser skips, for a hidden tab or a newer one, still shows the page.
  transition.ready.catch(() => {})
  void transition.finished.finally(() => {
    // A newer transition may have taken over the mark.
    if (root.dataset.turn === kind) {
      delete root.dataset.turn
      delete root.dataset.dir
    }
    document.querySelectorAll<HTMLElement>('[data-plate]').forEach((p) => { p.style.viewTransitionName = '' })
  })
}
