// Decisions of the page worth testing on their own; type imports only, so Node can run this file.
import type { AgentSettings, LogEntry, Service, Status } from './api'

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

// from and to are seconds within the day; status 0 is no data.
export type Part = { from: number; to: number; status: number; cause?: string; detail?: string }
export type DayTotals = { date: string; up: number; degraded: number; down: number; parts?: Part[] }

// The parts of a day with the unknown stretches before and between them filled in.
export function daySpans(parts: Part[] = []): Part[] {
  const out: Part[] = []
  let end = 0
  for (const p of parts) {
    if (p.from > end) out.push({ from: end, to: p.from, status: 0 })
    out.push(p)
    end = p.to
  }
  return out
}
export type Point = { t: number; min: number; avg: number; max: number; n: number; fails: number }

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

export const adminTabs = ['services', 'checks', 'tags', 'incidents', 'statuses', 'agents', 'issues', 'notifications', 'appearance', 'settings'] as const
export type AdminTab = (typeof adminTabs)[number]

// What /admin/<tab>/<item> opens; an address that names nothing is sent to one that does.
export function adminPlace(tab?: string, item?: string): { tab: AdminTab; item: string | undefined } | { redirect: string } {
  const found = adminTabs.find((t) => t === tab?.toLowerCase())
  if (!found) return { redirect: '/admin/services' }
  if (item && found !== 'services' && found !== 'agents') return { redirect: `/admin/${found}` }
  return { tab: found, item }
}

/** Which way a move between two admin addresses goes down the list of tabs: 1 to a lower one, -1 to a higher one, 0 within one. */
export function tabDirection(from: string, to: string): -1 | 0 | 1 {
  const at = (p: string) => adminTabs.findIndex((t) => t === p.split('/')[2])
  return Math.sign(at(to) - at(from)) as -1 | 0 | 1
}

/** What is wrong, in the page's words: {a} is the agent, {d} the detail. */
export const issueText = (template: string, { subject = '', detail = '' }: { subject?: string; detail?: string }) =>
  template.replace(/\{[ad]\}/g, (mark) => (mark === '{a}' ? subject : detail))

export const severities = ['critical', 'warning', 'notice'] as const
export type Severity = (typeof severities)[number]

/** Critical: monitoring or data is at risk now. Warning: something does not work. Notice: worth a look. */
export function severity({ kind, detail = '' }: { kind: string; detail?: string }): Severity {
  if (['agentOffline', 'agentBlocked', 'agentAddress', 'backup'].includes(kind)) return 'critical'
  // A disk this full is about to stop things.
  if (kind === 'disk') return parseInt(detail) >= 95 ? 'critical' : 'warning'
  return ['memory', 'cpu', 'agentSettings', 'agentVersion'].includes(kind) ? 'notice' : 'warning'
}

export const bySeverity = <T extends { kind: string; detail?: string }>(issues: T[]) =>
  [...issues].sort((a, b) => severities.indexOf(severity(a)) - severities.indexOf(severity(b)))

// The services of one group in page order; group 0 holds those outside any.
export type Shelf = { group: number; ids: number[] }

export const placeOf = (layout: Shelf[], service: number) => layout.find((s) => s.ids.includes(service))?.group
export const flat = (layout: Shelf[]) => layout.flatMap((s) => s.ids)

/** Whether two values of a form say the same: what is unset, off or empty counts as absent. */
export function same(a: unknown, b: unknown): boolean {
  const blank = (v: unknown): boolean =>
    v === undefined || v === false || v === '' || (typeof v === 'object' && v !== null && Object.values(v).every(blank))
  if (blank(a) && blank(b)) return true
  if (typeof a !== 'object' || typeof b !== 'object' || !a || !b) return a === b
  const [x, y] = [a as Record<string, unknown>, b as Record<string, unknown>]
  return Object.keys({ ...x, ...y }).every((key) => same(x[key], y[key]))
}

/** Which tab of the service dialog holds a value the server refused. */
export const tabOf = (field: string): 'checks' | 'look' =>
  /^(checks|rule)(\.|$)/.test(field) || field === 'view' || field === 'internal' ? 'checks' : 'look'

/** Checks in the order the checks tab shows them: by the name of the service, or by type and then service. */
export function sortChecks<T extends { name: string; type: string }>(rows: T[], by: 'service' | 'type'): T[] {
  const name = (a: T, b: T) => a.name.localeCompare(b.name)
  const type = (a: T, b: T) => a.type.localeCompare(b.type)
  return [...rows].sort(by === 'service' ? (a, b) => name(a, b) || type(a, b) : (a, b) => type(a, b) || name(a, b))
}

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

export const darkPage = '#0f172a'
const defaultAccent = '#1447e6'

const rgb = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16))

function luminance(hex: string) {
  const [r, g, b] = rgb(hex).map((v) => (v / 255 <= 0.04045 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4))
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

export function contrast(a: string, b: string) {
  const [low, high] = [luminance(a), luminance(b)].sort((x, y) => x - y)
  return (high + 0.05) / (low + 0.05)
}

// The colour moved towards white or black only as far as it takes to stand out.
function standOut(color: string, page: string, wanted: number) {
  const towards = luminance(page) < 0.5 ? 255 : 0
  for (let part = 0; part < 1; part += 0.02) {
    const mixed = '#' + rgb(color).map((v) => Math.round(v + (towards - v) * part).toString(16).padStart(2, '0')).join('')
    if (contrast(mixed, page) >= wanted) return mixed
  }
  return towards ? '#ffffff' : '#000000'
}

/** What the chosen accent becomes in a theme: a button, the text on it, and the accent used as text or a line. */
export function themeColors(chosen: string, dark: boolean) {
  const base = chosen || defaultAccent
  const page = dark ? darkPage : '#ffffff'
  const accent = dark ? standOut(base, page, 3) : base
  const on = contrast('#ffffff', accent) >= contrast('#000000', accent) ? '#ffffff' : '#000000'
  return { accent, on, ink: standOut(base, page, 4.5) }
}

/** The size a cut part of a picture is saved at. */
export function outputSize(width: number, height: number, longest: number, vector = false) {
  // A drawing has no pixels of its own to lose, so it is drawn as large as allowed.
  const fit = longest / Math.max(width, height)
  const scale = vector ? fit : Math.min(1, fit)
  return { width: Math.round(width * scale), height: Math.round(height * scale) }
}

/** A name in the language of the page, or as it was first written. */
export const named = (x: { name: string; translations?: Record<string, string> }, language: string) => x.translations?.[language] || x.name

/** A degraded service still answers, so it counts as up, as the server counts it. */
export const dayUptime = (d: DayTotals) => (d.up + d.degraded + d.down ? (100 * (d.up + d.degraded)) / (d.up + d.degraded + d.down) : null)

/** Hue in degrees, saturation and lightness in percent. */
export function hexToHsl(hex: string): [number, number, number] {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
  const max = Math.max(r, g, b)
  const span = max - Math.min(r, g, b)
  const l = max - span / 2
  if (!span) return [0, 0, Math.round(l * 100)]
  const h = max === r ? ((g - b) / span + 6) % 6 : max === g ? (b - r) / span + 2 : (r - g) / span + 4
  return [Math.round(h * 60), Math.round((span / (1 - Math.abs(2 * l - 1))) * 100), Math.round(l * 100)]
}

export function hslToHex(h: number, s: number, l: number) {
  const channel = (n: number) => {
    const k = (n + h / 30) % 12
    const v = l / 100 - (s / 100) * Math.min(l / 100, 1 - l / 100) * Math.max(-1, Math.min(k - 3, 9 - k, 1))
    return Math.round(v * 255).toString(16).padStart(2, '0')
  }
  return `#${channel(0)}${channel(8)}${channel(4)}`
}

// The cells of a month in weeks that start on Monday; 0 is a blank before the first.
export function monthDays(year: number, month: number): number[] {
  const blanks = (new Date(year, month, 1).getDay() + 6) % 7
  const days = new Date(year, month + 1, 0).getDate()
  return [...Array<number>(blanks).fill(0), ...Array.from({ length: days }, (_, i) => i + 1)]
}

/** How much a day bar stretches, `distance` bars from the one pointed at: a spike with smooth feet. */
export function lift(distance: number): number {
  return 1 + 0.55 * (1 - Math.min(Math.abs(distance) / 7, 1)) ** 2.5
}

/** How long, in its two largest parts, at least a minute: "1 d 3 h". */
export function duration(ms: number, [day, hour, minute]: string[]): string {
  const total = Math.max(1, Math.round(ms / 60000))
  const parts: [number, string][] = [[Math.floor(total / 1440), day], [Math.floor(total / 60) % 24, hour], [total % 60, minute]]
  const first = parts.findIndex(([n]) => n > 0)
  return parts.slice(first, first + 2).filter(([n]) => n > 0).map(([n, unit]) => `${n} ${unit}`).join(' ')
}

/**
 * The one status a day's bar shows: the first in the list, which runs from the worst. Maintenance shows
 * only on a day with nothing else known; 0 is a day with nothing known at all.
 */
export function dayWorst(parts: Part[] = [], statuses: { id: number; builtin?: string }[]): number {
  const has = (id: number) => parts.some((p) => p.status === id)
  const worst = statuses.find((s) => s.builtin !== 'nodata' && s.builtin !== 'maintenance' && has(s.id))
  return (worst ?? statuses.find((s) => s.builtin === 'maintenance' && has(s.id)))?.id ?? (has(-1) ? -1 : 0)
}

/** The uptime of several days together, counted as the server counts it. */
export const spanUptime = (days: DayTotals[]) => dayUptime(days.reduce(
  (all, d) => ({ date: '', up: all.up + d.up, degraded: all.degraded + d.degraded, down: all.down + d.down }), { date: '', up: 0, degraded: 0, down: 0 }))

/**
 * The colour of a caption that lies on the light of a logo, '' where the usual grey reads well. The logo is its
 * average colour and how much of it is opaque; strength is that of the light.
 */
export function captionColor([r, g, b, opaque]: number[], dark: boolean, strength: number): string {
  const card = dark ? [22, 29, 45] : [255, 255, 255]
  const under = '#' + [r, g, b].map((v, i) => Math.round(card[i] + (v - card[i]) * strength * opaque).toString(16).padStart(2, '0')).join('')
  if (contrast(dark ? '#b3c0d4' : '#4b5a70', under) >= 4.5) return ''
  return contrast('#ffffff', under) > contrast('#0f172a', under) ? '#ffffff' : '#0f172a'
}

/** The same values as the lines of .env that Docker takes: "server: x" becomes "VIY_SERVER=x". */
export const envOf = (config: string) => config.replace(/^(\w+): /gm, (_, key: string) => `VIY_${key.toUpperCase()}=`)

/**
 * How the move between two addresses is shown: into the panel and out of it sideways, between its
 * tabs, a service's plate to its page and back, anything else by fading. "" is not shown at all.
 */
export function transitionKind(from: string, to: string): '' | 'in' | 'out' | 'tab' | 'plate' | 'fade' {
  const panel = (p: string) => p === '/admin' || p.startsWith('/admin/')
  const service = (p: string) => /^\/services\/\d+$/.test(p)
  // "/admin" only passes on to its first tab.
  if (from === to || from === '/admin') return ''
  if (panel(from) !== panel(to)) return panel(to) ? 'in' : 'out'
  if (panel(to)) return 'tab'
  return (from === '/' && service(to)) || (to === '/' && service(from)) ? 'plate' : 'fade'
}

type Held = { id: number; services: number[] }

/** Pressing a tag picks its services; pressing it again drops those no other pressed tag holds. */
export function toggleTag(services: Set<number>, pressed: Set<number>, tag: number, tags: Held[]) {
  const next = new Set(services)
  const down = new Set(pressed)
  const own = tags.find((t) => t.id === tag)?.services ?? []
  if (down.delete(tag)) {
    const still = new Set(tags.filter((t) => down.has(t.id)).flatMap((t) => t.services))
    for (const s of own) if (!still.has(s)) next.delete(s)
  } else {
    down.add(tag)
    for (const s of own) next.add(s)
  }
  return { services: next, pressed: down }
}

type Marked = { id: number; status: number }

/** The services and statuses a template stands for, with its tags as they are today. */
export function spread({ tags = [], services, overrides = [] }: { tags?: Marked[]; services: Marked[]; overrides?: Marked[] }, all: Held[]): Marked[] {
  const out = new Map<number, number>()
  for (const tag of tags) for (const s of all.find((t) => t.id === tag.id)?.services ?? []) out.set(s, tag.status)
  for (const o of overrides) if (out.has(o.id)) out.set(o.id, o.status)
  for (const s of services) if (!out.has(s.id)) out.set(s.id, s.status)
  return [...out].sort((a, b) => a[0] - b[0]).map(([id, status]) => ({ id, status }))
}

/** The locale to format times and dates in: the site's language, with the clock (12 or 24 hours) of the system, and for English its date order (month first or day first). */
export function timeTag(language: string, hourCycle: string | undefined, monthFirst: boolean): string {
  const base = language === 'en' ? (monthFirst ? 'en-US' : 'en-GB') : language
  return hourCycle ? `${base}-u-hc-${hourCycle}` : base
}

/** How many edits of a service wait to be saved: each changed, added or removed check, and each changed setting of the service itself. */
export function countChanges(saved: Service, draft: Service): number {
  const own = (['view', 'rule', 'group', 'tags'] as const).filter((k) => !same(saved[k], draft[k])).length
  const kept = draft.checks.filter((c) => {
    const old = saved.checks.find((o) => c.id && o.id === c.id)
    return !old || !same(c, old)
  }).length
  return own + kept + saved.checks.filter((o) => !draft.checks.some((c) => c.id === o.id)).length
}

/** What visitors get of a service at its level of view: the badge alone, the days and a page, or the response graph as well. */
export const shows = (view: Service['view'], what: 'days' | 'page' | 'graph') => (what === 'graph' ? view === 'history' : view !== 'status')

/** Folds runs that came out alike (same level and reason) one after another into one line; the line keeps the latest of them. */
export function foldRepeats(entries: LogEntry[]): (LogEntry & { from: number; to: number; count: number })[] {
  const rows: (LogEntry & { from: number; to: number; count: number })[] = []
  for (const e of entries) {
    const last = rows[rows.length - 1]
    if (last && last.level === e.level && (last.reason ?? '') === (e.reason ?? '')) rows[rows.length - 1] = { ...e, from: last.from, to: e.at, count: last.count + 1 }
    else rows.push({ ...e, from: e.at, to: e.at, count: 1 })
  }
  return rows
}
