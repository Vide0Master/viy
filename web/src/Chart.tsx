import { useEffect, useId, useRef, useState, type PointerEvent, type ReactNode } from 'react'
import { Segmented } from './Controls'
import type { Strings } from './i18n'
import { niceTop, segments, stepOf, type Point } from './rules'
import { tag } from './clock'

export const spans = ['5m', '1h', '24h', '7d', '30d', '90d'] as const
export type Span = (typeof spans)[number]

export function SpanPicker({ t, value, onChange }: { t: Strings; value: Span; onChange: (s: Span) => void }) {
  return <Segmented label={t.history.period} value={value} options={spans.map((s) => [s, t.history.spans[s]])} onChange={onChange} />
}

export const share = (uptime: number | null) => (uptime === null ? '' : `${(Math.floor(uptime * 100) / 100).toFixed(2)}%`)

const width = 600
const height = 160
const left = 48

/** A number that glides to its new value, so that a change of scale is seen happening; a log scale suits spans, which differ by orders. */
function useTween(target: number, log = false) {
  const [value, setValue] = useState(target)
  const at = useRef(target)
  useEffect(() => {
    const start = at.current
    if (start === target || matchMedia('(prefers-reduced-motion: reduce)').matches) {
      at.current = target
      setValue(target)
      return
    }
    const t0 = performance.now()
    const mix = (k: number) => (log ? Math.exp(Math.log(start) + (Math.log(target) - Math.log(start)) * k) : start + (target - start) * k)
    let frame = 0
    const step = (now: number) => {
      const k = Math.min(1, (now - t0) / 350)
      at.current = k === 1 ? target : mix(1 - (1 - k) ** 3)
      setValue(at.current)
      if (k < 1) frame = requestAnimationFrame(step)
    }
    frame = requestAnimationFrame(step)
    return () => cancelAnimationFrame(frame)
  }, [target, log])
  return value
}

/** A line of averages over a band from minimum to maximum; failures are marks on the floor. */
export function Chart({ t, locale, points, span, unit, top: fixed, label, chips, head, bare, table = true }:
  { t: Strings; locale: string; points: Point[]; span: Span; unit: string; top?: number; label: string; chips?: ReactNode; head?: ReactNode; bare?: boolean; table?: boolean }) {
  const h = t.history
  const clip = `c${useId().replace(/:/g, '')}`
  const lengthTarget = { '5m': 300, '1h': 3600, '24h': 86400, '7d': 7 * 86400, '30d': 30 * 86400, '90d': 90 * 86400 }[span] * 1000
  const length = useTween(lengthTarget, true)
  const top = useTween(fixed ?? niceTop(points.length ? Math.max(...points.map((p) => p.max)) : 1))
  const [hover, setHover] = useState<number>()
  // What stands at the other side of the title stays even with nothing to draw.
  const title = bare ? null : (
    <figcaption className="flex flex-wrap items-center justify-between gap-2">
      {chips ?? <span className="text-sm font-medium break-all">{label}</span>}
      {head}
    </figcaption>
  )
  const nothing = points.length === 0 ? h.noData : points.every((p) => p.n === 0) ? `${h.noAnswers} ${h.failures}: ${points.reduce((n, p) => n + p.fails, 0)}` : ''
  if (nothing) return <figure className="flex min-w-0 flex-col gap-3">{title}<p className="text-sm text-slate-500">{nothing}</p></figure>
  const end = Math.max(Date.now(), points[points.length - 1].t)
  const x = (time: number) => left + ((time - (end - length)) / length) * (width - left)
  const y = (v: number) => height - (Math.min(v, top) / top) * (height - 8)
  const when = (time: number) => new Date(time).toLocaleString(tag(locale), length > 86400_000 ? { dateStyle: 'short', timeStyle: 'short' } : { timeStyle: 'medium' })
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
      {title && <div className="mb-2">{title}</div>}
      <svg viewBox={`0 0 ${width} ${height + 4}`} className="w-full touch-pan-y" role="img" aria-label={`${label}. ${describe(shown)}`}
        onPointerMove={move} onPointerLeave={() => setHover(undefined)}>
        {[0, 0.5, 1].map((f) => (
          <g key={f}>
            <line x1={left} x2={width} y1={y(top * f)} y2={y(top * f)} className="stroke-slate-200" />
            <text x={left - 6} y={y(top * f) + 4} textAnchor="end" fontSize="11" className="fill-slate-500">{Math.round(top * f * 10) / 10}</text>
          </g>
        ))}
        <clipPath id={clip}><rect x={left} y={0} width={width - left} height={height + 4} /></clipPath>
        <g clipPath={`url(#${clip})`}>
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
        </g>
        {hover !== undefined && <line x1={x(shown.t)} x2={x(shown.t)} y1="0" y2={height} className="stroke-slate-500" strokeDasharray="3 3" />}
      </svg>
      <p className="min-h-5 text-sm text-slate-600">{describe(shown)}</p>
      {table && <details className="text-sm">
        <summary className="cursor-pointer text-slate-500">{h.table}{points.some((p) => p.fails) ? ` · ${h.redMarks}` : ''}</summary>
        <ul className="mt-1 max-h-48 overflow-y-auto">
          {[...points].reverse().map((p) => <li key={p.t}>{describe(p)}</li>)}
        </ul>
      </details>}
    </figure>
  )
}
