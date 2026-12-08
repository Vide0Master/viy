// Light or dark is the visitor's choice; the accent is the administrator's.
import { useEffect, useState } from 'react'
import { themeColors } from './rules'

export const themes = ['system', 'light', 'dark'] as const
export type Theme = (typeof themes)[number]

const prefersDark = () => matchMedia('(prefers-color-scheme: dark)')
const saved = (): Theme => themes.find((t) => t === localStorage.getItem('viy.theme')) ?? 'system'

const isDark = (theme: Theme) => theme === 'dark' || (theme === 'system' && prefersDark().matches)

/** A change from light to dark or back dissolves one into the other, where the browser can. */
function change(theme: Theme, accent: string) {
  const root = document.documentElement
  const turns = root.classList.contains('dark') !== isDark(theme)
  if (!turns || !document.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches) return apply(theme, accent)
  root.dataset.turn = 'theme'
  const transition = document.startViewTransition(() => apply(theme, accent))
  transition.ready.catch(() => {})
  void transition.finished.finally(() => {
    if (root.dataset.turn === 'theme') delete root.dataset.turn
  })
}

function apply(theme: Theme, accent: string) {
  const dark = isDark(theme)
  const root = document.documentElement
  root.classList.toggle('dark', dark)
  const c = themeColors(accent, dark)
  root.style.setProperty('--color-accent', c.accent)
  root.style.setProperty('--color-on-accent', c.on)
  root.style.setProperty('--color-accent-ink', c.ink)
}

/** Called before the first render, so a dark page does not flash white. */
export const applySavedTheme = () => apply(saved(), localStorage.getItem('viy.accent') ?? '')

/** accent is undefined until the server has said what it is. */
export function useTheme(accent: string | undefined) {
  const [theme, setTheme] = useState(saved)
  useEffect(() => {
    if (accent !== undefined) localStorage.setItem('viy.accent', accent)
    localStorage.setItem('viy.theme', theme)
    const show = () => change(theme, accent ?? localStorage.getItem('viy.accent') ?? '')
    show()
    const system = prefersDark()
    system.addEventListener('change', show)
    return () => system.removeEventListener('change', show)
  }, [theme, accent])
  return [theme, setTheme] as const
}
