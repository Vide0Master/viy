import { useState, type KeyboardEvent, type PointerEvent } from 'react'
import type { Strings } from './i18n'
import { dayLevel, dayUptime, niceTop, segments, stepOf, type DayTotals, type Point } from './rules'

export const spans = ['5m', '1h', '24h', '7d', '30d', '90d'] as const
export type Span = (typeof spans)[number]

export function SpanPicker({ t, value, onChange }: { t: Strings; value: Span; onChange: (s: Span) => void }) {
  return (
    <div role="group" aria-label={t.history.period} className="flex flex-wrap gap-1">
      {spans.map((s) => (
        <button key={s} type="button" aria-pressed={s === value} onClick={() => onChange(s)}
          className={`button-quiet ${s === value ? 'border-accent-ink bg-slate-100 font-semibold' : ''}`}>{t.history.spans[s]}</button>
      ))}
    </div>
  )
}

const dayColor = { up: '#2fbf71', degraded: '#d99a00', down: '#e5484d', none: 'var(--color-slate-200)' }
const minutes = (seconds: number) => Math.ceil(seconds / 60)

export const share = (uptime: number | null) => (uptime === null ? '' : `${(Math.floor(uptime * 100) / 100).toFixed(2)}%`)

/** One bar per day. A card says what the bar under the pointer, or picked by the arrow keys, stands for. */
export function DayBars({ t, days, uptime }: { t: Strings; days: DayTotals[]; uptime: number | null }) {
  const h = t.history
  const [at, setAt] = useState<number>()
  const day = at === undefined ? undefined : days[at]
  const pick = (e: PointerEvent<HTMLDivElement>) => {
    const box = e.currentTarget.getBoundingClientRect()
    setAt(Math.max(0, Math.min(days.length - 1, Math.floor(((e.clientX - box.left) / box.width) * days.length))))
  }
  const step = (e: KeyboardEvent) => {
    const by = { ArrowLeft: -1, ArrowRight: 1 }[e.key]
    if (e.key === 'Escape') setAt(undefined)
    if (!by) return
    e.preventDefault()
    setAt(Math.max(0, Math.min(days.length - 1, (at ?? days.length) + by)))
  }
  return (
    <div className="flex flex-col gap-1">
      <div className="relative">
        <div role="group" tabIndex={0} aria-label={`${days.length} ${h.days}. ${h.uptime}: ${share(uptime) || h.noData}`} className="flex h-8 touch-pan-y gap-px rounded-sm"
          onPointerMove={pick} onPointerDown={pick} onKeyDown={step} onBlur={() => setAt(undefined)}
          // A finger leaves as soon as it lifts; its card stays until something else is touched.
          onPointerLeave={(e) => { if (e.pointerType === 'mouse') setAt(undefined) }}>
          {days.map((d, i) => <span key={d.date} className={`min-w-0 flex-1 rounded-sm transition ${i === at ? 'scale-y-125' : ''}`} style={{ background: dayColor[dayLevel(d)] }} />)}
        </div>
        <div role="status" className="pointer-events-none absolute bottom-full z-10 mb-2 w-max max-w-full"
          // The card slides from hanging right of the first bar to left of the last, so it never leaves the row.
          style={day && { left: `${((at! + 0.5) / days.length) * 100}%`, translate: `-${((at! + 0.5) / days.length) * 100}%` }}>
          {day && <DayCard t={t} day={day} />}
        </div>
      </div>
      <div className="flex justify-between text-xs text-slate-500">
        <span>{days.length} {h.days}</span>
        <span>{uptime === null ? h.noData : `${h.uptime} ${share(uptime)}`}</span>
      </div>
    </div>
  )
}

function DayCard({ t, day }: { t: Strings; day: DayTotals }) {
  const h = t.history
  const level = dayLevel(day)
  const date = new Date(`${day.date}T00:00:00Z`).toLocaleDateString(document.documentElement.lang, { dateStyle: 'long', timeZone: 'UTC' })
  const row = (name: string, value: string, color?: string) => (
    <span className="flex items-center gap-2">
      {color && <span aria-hidden="true" className="size-2 rounded-full" style={{ background: color }} />}
      <span className="flex-1 first-letter:uppercase">{name}</span>
      <span className="font-semibold tabular-nums">{value}</span>
    </span>
  )
  return (
    <div className="glass flex min-w-44 flex-col gap-1 rounded-2xl bg-card/90 px-3.5 py-2.5 text-sm">
      <strong>{date}</strong>
      {level === 'none' ? <span className="text-slate-500">{h.noData}</span> : (
        <>
          {row(h.uptime, share(dayUptime(day)))}
          {row(h.down, `${minutes(day.down)} ${h.min}`, dayColor.down)}
          {row(h.degraded, `${minutes(day.degraded)} ${h.min}`, dayColor.degraded)}
        </>
      )}
    </div>
  )
}

const width = 600
const height = 160
const left = 48

/** A line of averages over a band from minimum to maximum; failures are marks on the floor. */
export function Chart({ t, locale, points, span, unit, top: fixed, label }:
  { t: Strings; locale: string; points: Point[]; span: Span; unit: string; top?: number; label: string }) {
  const h = t.history
  const [hover, setHover] = useState<number>()
  if (points.length === 0) return <p className="text-sm text-slate-500">{h.noData}</p>
  const length = { '5m': 300, '1h': 3600, '24h': 86400, '7d': 7 * 86400, '30d': 30 * 86400, '90d': 90 * 86400 }[span] * 1000
  const end = Math.max(Date.now(), points[points.length - 1].t)
  const x = (time: number) => left + ((time - (end - length)) / length) * (width - left)
  const top = fixed ?? niceTop(Math.max(...points.map((p) => p.max)))
  const y = (v: number) => height - (Math.min(v, top) / top) * (height - 8)
  const when = (time: number) => new Date(time).toLocaleString(locale, length > 86400_000 ? { dateStyle: 'short', timeStyle: 'short' } : { timeStyle: 'medium' })
  const value = (v: number) => `${Math.round(v * 10) / 10} ${unit}`
  const describe = (p: Point) => [
    when(p.t),
    p.n > 0 && `${value(p.avg)}${p.max > p.min ? ` (${value(p.min)} – ${value(p.max)})` : ''}`,
    p.fails > 0 && `${h.failures}: ${p.fails}`,
  ].filter(Boolean).join(' · ')

  function move(e: PointerEvent<SVGSVGElement>) {
    const box = e.currentTarget.getBoundingClientRect()
    const at = ((e.clientX - box.left) / box.width) * width
    let best = 0
    points.forEach((p, i) => { if (Math.abs(x(p.t) - at) < Math.abs(x(points[best].t) - at)) best = i })
    setHover(best)
  }
  const shown = points[hover ?? points.length - 1] ?? points[points.length - 1]

  return (
    <figure className="flex min-w-0 flex-col gap-1">
      <figcaption className="text-sm font-medium break-all">{label}</figcaption>
      <svg viewBox={`0 0 ${width} ${height + 4}`} className="w-full touch-pan-y" role="img" aria-label={`${label}. ${describe(shown)}`}
        onPointerMove={move} onPointerLeave={() => setHover(undefined)}>
        {[0, 0.5, 1].map((f) => (
          <g key={f}>
            <line x1={left} x2={width} y1={y(top * f)} y2={y(top * f)} className="stroke-slate-200" />
            <text x={left - 6} y={y(top * f) + 4} textAnchor="end" fontSize="11" className="fill-slate-500">{Math.round(top * f * 10) / 10}</text>
          </g>
        ))}
        {segments(points, stepOf(points)).map((run) => (
          <g key={run[0].t}>
            <path d={`M${run.map((p) => `${x(p.t)},${y(p.max)}`).join('L')}L${[...run].reverse().map((p) => `${x(p.t)},${y(p.min)}`).join('L')}Z`}
              className="fill-accent-ink" opacity="0.18" />
            {run.length === 1
              ? <circle cx={x(run[0].t)} cy={y(run[0].avg)} r="2" className="fill-accent-ink" />
              : <path d={`M${run.map((p) => `${x(p.t)},${y(p.avg)}`).join('L')}`} fill="none" className="stroke-accent-ink" strokeWidth="2" strokeLinejoin="round" />}
          </g>
        ))}
        {points.filter((p) => p.fails > 0).map((p) => <rect key={p.t} x={x(p.t) - 1.5} y={height - 10} width="3" height="10" fill="#e5484d" />)}
        {hover !== undefined && <line x1={x(shown.t)} x2={x(shown.t)} y1="0" y2={height} className="stroke-slate-500" strokeDasharray="3 3" />}
      </svg>
      <p className="min-h-5 text-sm text-slate-600">{describe(shown)}</p>
      <details className="text-sm">
        <summary className="cursor-pointer text-slate-500">{h.table}{points.some((p) => p.fails) ? ` · ${h.redMarks}` : ''}</summary>
        <ul className="mt-1 max-h-48 overflow-y-auto">
          {[...points].reverse().map((p) => <li key={p.t}>{describe(p)}</li>)}
        </ul>
      </details>
    </figure>
  )
}
