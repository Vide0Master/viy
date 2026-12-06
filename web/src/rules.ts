// Decisions of the page worth testing on their own; type imports only, so Node can run this file.
import type { AgentSettings, Status } from './api'

// A new status is checked first, so it starts with an unfinished condition: the
// server refuses to save it until the admin says when it applies.
export const newStatus: Status =
  { id: 0, name: '', icon: 'info', color: '#6b7280', effect: 'degraded', condition: { kind: 'code', count: 1 } }

// Named, so that in a group Telegram's privacy mode cannot keep it from the bot.
export const bindCommand = (bot: string, code: string) => `/bind@${bot} ${code}`

export type Block = { kind: 'heading' | 'item' | 'text'; parts: { bold: boolean; text: string }[] }

// Release notes come from outside: headings, items and bold are all that is understood.
export function parseNotes(text: string): Block[] {
  return text.split('\n').map((l) => l.trimEnd()).filter(Boolean).map((line) => {
    const marker = /^(#{1,6}|-) /.exec(line)?.[0] ?? ''
    const kind: Block['kind'] = marker === '' ? 'text' : marker === '- ' ? 'item' : 'heading'
    // Odd pieces sat between a pair of "**"; an unpaired one stays as it is.
    const pieces = line.slice(marker.length).split(/\*\*(.+?)\*\*/)
    return { kind, parts: pieces.map((text, i) => ({ bold: i % 2 === 1, text })).filter((p) => p.text) }
  })
}

// The branch a build was made on says nothing about its code.
const code = (version: string) => version.replace(/(\+[0-9a-f]+)\..*$/, '$1')

// An agent that never connected has no version to compare.
export const differs = (agent: string, aggregator: string) => agent !== '' && code(agent) !== code(aggregator)

const project = 'https://github.com/Vide0Master/viy/'

export type Build = { commit: string; branch: string }

// scripts/version.sh ends a version with +<commit>.<branch>; on a tag there is no branch.
export function buildOf(version: string): Build | null {
  const m = /^[^+]+\+([0-9a-f]{7,40})(?:\.(.+))?$/.exec(version)
  return m && { commit: m[1], branch: m[2] ?? 'release' }
}

export const compareUrl = ({ commit, branch }: Build) =>
  `https://api.github.com/repos/Vide0Master/viy/compare/${commit}...${branch.split('/').map(encodeURIComponent).join('/')}`

export type Comparison = { ahead: number; behind: number; subjects: string[]; url: string }

// GitHub lists commits oldest first; the newest are the ones worth showing.
export function readComparison(answer: any): Comparison {
  const { ahead_by: ahead, behind_by: behind, commits, html_url: url } = answer
  if (typeof ahead !== 'number' || typeof behind !== 'number' || !Array.isArray(commits)) throw new Error('unreadable')
  return {
    ahead, behind,
    subjects: commits.map((c) => String(c.commit.message).split('\n')[0]).reverse().slice(0, 20),
    url: typeof url === 'string' && url.startsWith(project) ? url : '',
  }
}

// "/" shows what a guest sees to everybody; signing in and managing happen at "/admin".
export function screen(at: '/' | '/admin', session?: { loggedIn: boolean; needsSetup: boolean }) {
  if (at === '/') return session?.needsSetup && !session.loggedIn ? 'toAdmin' : 'public'
  if (!session) return 'wait'
  return session.loggedIn ? 'admin' : 'login'
}

export function passwordMayTravel({ protocol, hostname }: { protocol: string; hostname: string }) {
  return protocol === 'https:' || hostname === 'localhost' || hostname === '[::1]' || /^127(\.\d{1,3}){3}$/.test(hostname)
}

export type DayTotals = { date: string; up: number; degraded: number; down: number }
export type Point = { t: number; min: number; avg: number; max: number; n: number; fails: number }

export const dayLevel = (d: DayTotals) => (d.down ? 'down' : d.degraded ? 'degraded' : d.up ? 'up' : 'none')

// Events, newest first, split by the day they happened where the reader is.
export function groupByDay<E extends { at: number }>(events: E[]): E[][] {
  const days: E[][] = []
  for (const e of [...events].sort((a, b) => b.at - a.at)) {
    const last = days.at(-1)
    if (last && new Date(last[0].at).toDateString() === new Date(e.at).toDateString()) last.push(e)
    else days.push([e])
  }
  return days
}

// The usual distance between points; checks have their own intervals, so it is read off the data.
export function stepOf(points: { t: number }[]) {
  const gaps = points.slice(1).map((p, i) => p.t - points[i].t).sort((a, b) => a - b)
  return gaps[Math.floor((gaps.length - 1) / 2)] ?? 0
}

// Runs of measured points; a missed stretch or a moment of failures only ends a run.
export function segments<P extends Point>(points: P[], step: number): P[][] {
  const out: P[][] = []
  let run: P[] = []
  for (const p of points) {
    if (run.length && (p.n === 0 || p.t - run[run.length - 1].t > step * 2.5)) {
      out.push(run)
      run = []
    }
    if (p.n > 0) run.push(p)
  }
  if (run.length) out.push(run)
  return out
}

export function niceTop(max: number) {
  if (max <= 1) return 1
  const unit = 10 ** Math.floor(Math.log10(max))
  return [1, 2, 5, 10].map((m) => m * unit).find((top) => top >= max)!
}

export const daysLeft = (until: string, now: number) => Math.floor((Date.parse(until) - now) / 86_400_000)

export function memorySize(bytes: number) {
  const mib = bytes / 1024 ** 2
  return mib < 1024 ? `${Math.round(mib)} MiB` : `${Math.round((mib / 1024) * 10) / 10} GiB`
}

const two = (n: number) => String(n).padStart(2, '0')

// A datetime-local field speaks local time without a zone; the server counts seconds. 0 is empty.
export function toLocalInput(seconds: number) {
  if (!seconds) return ''
  const d = new Date(seconds * 1000)
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}T${two(d.getHours())}:${two(d.getMinutes())}`
}

export const fromLocalInput = (value: string) => (value ? Math.floor(new Date(value).getTime() / 1000) : 0)

export const words = (text: string) => text.split(/[\s,]+/).filter(Boolean)

// What was set but the agent does not yet say it runs with.
export function pending(dictated: AgentSettings | null, reported: AgentSettings | null) {
  if (!dictated) return false
  const same = (key: keyof AgentSettings) => JSON.stringify(dictated[key]) === JSON.stringify(reported![key])
  return !reported || !(Object.keys(dictated) as (keyof AgentSettings)[]).every(same)
}

export const adminTabs = ['services', 'incidents', 'statuses', 'agents', 'notifications', 'settings'] as const
export type AdminTab = (typeof adminTabs)[number]

// What /admin/<tab>/<item> opens; an address that names nothing is sent to one that does.
export function adminPlace(tab?: string, item?: string): { tab: AdminTab; item: string | undefined } | { redirect: string } {
  const found = adminTabs.find((t) => t === tab?.toLowerCase())
  if (!found) return { redirect: '/admin/services' }
  if (item && found !== 'services' && found !== 'agents') return { redirect: `/admin/${found}` }
  return { tab: found, item }
}

// The services of one group in page order; group 0 holds those outside any.
export type Shelf = { group: number; ids: number[] }

export const placeOf = (layout: Shelf[], service: number) => layout.find((s) => s.ids.includes(service))?.group
export const flat = (layout: Shelf[]) => layout.flatMap((s) => s.ids)

/** The list with id put where over stands; the same list when there is nothing to do. */
export function reordered(ids: number[], id: number, over: number) {
  const from = ids.indexOf(id)
  const to = ids.indexOf(over)
  if (from < 0 || to < 0 || from === to) return ids
  const out = ids.filter((x) => x !== id)
  out.splice(to, 0, id)
  return out
}

/** A service dropped on another service, or on the free space of a group. */
export function moveService(layout: Shelf[], id: number, over: { service: number } | { group: number }, after = false): Shelf[] {
  const from = placeOf(layout, id)
  const to = 'group' in over ? over.group : placeOf(layout, over.service)
  if (from === undefined || to === undefined || !layout.some((s) => s.group === to)) return layout
  if (from === to) {
    if ('group' in over) return layout
    const shelf = layout.find((s) => s.group === to)!
    const ids = reordered(shelf.ids, id, over.service)
    return ids === shelf.ids ? layout : layout.map((s) => (s === shelf ? { ...s, ids } : s))
  }
  return layout.map((s) => {
    if (s.group === from) return { ...s, ids: s.ids.filter((x) => x !== id) }
    if (s.group !== to) return s
    const ids = [...s.ids]
    ids.splice('group' in over ? ids.length : ids.indexOf(over.service) + (after ? 1 : 0), 0, id)
    return { ...s, ids }
  })
}
