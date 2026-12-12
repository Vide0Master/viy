import { useEffect, useRef, useState, useSyncExternalStore, type KeyboardEvent, type PointerEvent } from 'react'
import { flushSync } from 'react-dom'
import type { StatusLook } from './api'
import { share } from './Chart'
import { languages, type Language } from './i18n'
import { daySpans, dayUptime, dayWorst, lift, spanUptime, type DayTotals, type Part } from './rules'
import { maintenanceLook, statusName } from './StatusBadge'
import { tag } from './clock'
import { Button } from './Controls'

const unknown = 'var(--color-slate-200)'
const ease = { duration: 320, easing: 'cubic-bezier(.2,.8,.2,1)' }

// The small and the large card are the same rows, so one can flow into the other.
function morph(pop: HTMLElement, change: () => void) {
  const box = (n: Element) => {
    const r = n.getBoundingClientRect()
    const p = pop.getBoundingClientRect()
    return { x: r.left - p.left, y: r.top - p.top, w: r.width, h: r.height }
  }
  const nodes = [...pop.querySelectorAll<HTMLElement>('.day-seg, .day-text')]
  const was = { w: pop.offsetWidth, h: pop.offsetHeight, boxes: nodes.map(box), radius: nodes.map((n) => getComputedStyle(n).borderRadius) }
  flushSync(change)
  if (!pop.animate || matchMedia('(prefers-reduced-motion: reduce)').matches) return
  const now = { w: pop.offsetWidth, h: pop.offsetHeight, boxes: nodes.map(box) }
  nodes.forEach((n, i) => {
    const from = was.boxes[i]
    const to = now.boxes[i]
    const move = `translate(${from.x - to.x}px, ${from.y - to.y}px)`
    if (!n.classList.contains('day-seg')) return void n.animate([{ transform: move }, { transform: 'none' }], ease)
    const still = { alignSelf: 'start', justifySelf: 'start' }
    n.animate([
      { ...still, transform: move, width: `${from.w}px`, height: `${from.h}px`, borderRadius: was.radius[i] },
      { ...still, transform: 'none', width: `${to.w}px`, height: `${to.h}px`, borderRadius: getComputedStyle(n).borderRadius },
    ], ease)
  })
  pop.querySelectorAll('.day-extra').forEach((n) => n.animate([{ opacity: 0 }, { opacity: 0, offset: 0.35 }, { opacity: 1 }], ease))
  pop.animate([{ width: `${was.w}px`, height: `${was.h}px` }, { width: `${now.w}px`, height: `${now.h}px` }], ease)
}

const narrow = matchMedia('(max-width: 639px)')
const watchNarrow = (changed: () => void) => {
  narrow.addEventListener('change', changed)
  return () => narrow.removeEventListener('change', changed)
}

type Props = { language: Language; statuses: StatusLook[]; days: DayTotals[]; uptime: number | null }

/** On a phone three months of bars are too thin to touch, so it gets one. */
export function DayBars({ days, uptime, ...rest }: Props) {
  const short = useSyncExternalStore(watchNarrow, () => narrow.matches) && days.length > 30
  const shown = short ? days.slice(-30) : days
  return <Bars key={shown.length} {...rest} days={shown} uptime={short ? spanUptime(shown) : uptime} />
}

/**
 * One bar per day, in the colour of the worst status it saw. A card says when each lasted for the
 * bar under the pointer or picked by the arrow keys; a click or Enter grows it to say what happened.
 */
function Bars({ language, statuses, days, uptime }: Props) {
  const t = languages[language]
  const h = t.history
  // The day stays chosen while its card fades out.
  const [at, setAt] = useState<number>()
  const [view, setView] = useState<'hidden' | 'small' | 'big'>('hidden')
  const [above, setAbove] = useState(false)
  // An open card slides to the next bar; one that opens appears in place.
  const [slide, setSlide] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const pop = useRef<HTMLDivElement>(null)
  const day = at === undefined ? undefined : days[at]
  const big = view === 'big'

  const indexAt = (e: { clientX: number; currentTarget: Element }) => {
    const box = e.currentTarget.getBoundingClientRect()
    return Math.max(0, Math.min(days.length - 1, Math.floor(((e.clientX - box.left) / box.width) * days.length)))
  }
  const show = (i: number) => {
    // The side is picked at once so that the large card will fit there too.
    const box = root.current!.getBoundingClientRect()
    setAbove(innerHeight - box.bottom <= 360 && box.top >= 360)
    setSlide(view !== 'hidden')
    setAt(i)
    setView('small')
  }
  const grow = (i: number) => {
    flushSync(() => show(i))
    morph(pop.current!, () => setView('big'))
  }
  // The large card stays large on its way, and flows into its new size.
  const move = (i: number) => {
    const node = pop.current!
    const was = { width: `${node.offsetWidth}px`, height: `${node.offsetHeight}px` }
    flushSync(() => { setSlide(true); setAt(i) })
    if (!node.animate || matchMedia('(prefers-reduced-motion: reduce)').matches) return
    node.animate([was, { width: `${node.offsetWidth}px`, height: `${node.offsetHeight}px` }], ease)
  }
  const close = () => setView('hidden')
  const hover = (e: PointerEvent<HTMLDivElement>) => { if (!big) show(indexAt(e)) }
  const key = (e: KeyboardEvent) => {
    if (e.key === 'Escape') return close()
    if ((e.key === 'Enter' || e.key === ' ') && view !== 'hidden') {
      e.preventDefault()
      return grow(at!)
    }
    const by = { ArrowLeft: -1, ArrowRight: 1 }[e.key]
    if (!by) return
    e.preventDefault()
    const next = Math.max(0, Math.min(days.length - 1, (view === 'hidden' ? days.length : at!) + by))
    if (big) move(next)
    else show(next)
  }

  useEffect(() => {
    if (!big) return
    const outside = (e: Event) => { if (!root.current?.contains(e.target as Node)) setView('hidden') }
    const escape = (e: globalThis.KeyboardEvent) => { if (e.key === 'Escape') setView('hidden') }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [big])

  const look = (id: number) => (id === maintenanceLook.id ? maintenanceLook : statuses.find((s) => s.id === id))
  const color = (id: number) => look(id)?.color ?? unknown
  const name = (p: Part) => { const s = look(p.status); return s ? statusName(s, language) : t.statusNames.nodata }

  return (
    <div className="flex flex-col gap-1">
      <div ref={root} className="relative">
        <div role="group" tabIndex={0} aria-label={`${days.length} ${h.days}. ${h.uptime}: ${share(uptime) || h.noData}`} className="flex h-8 cursor-pointer touch-pan-y gap-px rounded-sm"
          onPointerMove={hover} onPointerDown={hover} onClick={(e) => { const i = indexAt(e); if (!big) grow(i); else if (i === at) close(); else move(i) }}
          onKeyDown={key} onBlur={() => { if (!big) close() }}
          // A finger leaves as soon as it lifts; its card stays until something else is touched.
          onPointerLeave={(e) => { if (e.pointerType === 'mouse' && !big) close() }}>
          {days.map((d, i) => (
            <span key={d.date} className="min-w-0 flex-1 rounded-sm motion-safe:transition-[scale] motion-safe:duration-[60ms] motion-safe:ease-out"
              style={{ background: color(dayWorst(d.parts, statuses)), scale: view === 'hidden' || at === undefined ? undefined : `1 ${lift(i - at)}` }} />
          ))}
        </div>
        <div ref={pop} role="status" data-open={view === 'hidden' ? undefined : true} data-slide={slide || undefined}
          className={`day-pop glass absolute z-20 w-max max-w-full overflow-hidden rounded-2xl bg-card/90 px-3.5 py-2.5 text-sm ${big ? 'big' : ''} ${above ? 'bottom-full mb-2.5' : 'top-full mt-2.5'}`}
          // The card slides from hanging right of the first bar to left of the last, so it never leaves the row.
          style={day && { left: `${((at! + 0.5) / days.length) * 100}%`, translate: `-${((at! + 0.5) / days.length) * 100}%` }}>
          {day && <DayCard key={day.date} language={language} day={day} big={big} color={color} name={name} look={look} onClose={close} />}
        </div>
      </div>
      <div className="flex justify-between text-xs text-slate-500">
        <span className="lit">{days.length} {h.days}</span>
        <span>{uptime === null ? h.noData : `${h.uptime} ${share(uptime)}`}</span>
      </div>
    </div>
  )
}

function DayCard({ language, day, big, color, name, look, onClose }: {
  language: Language; day: DayTotals; big: boolean; color: (id: number) => string; name: (p: Part) => string; look: (id: number) => StatusLook | undefined; onClose: () => void
}) {
  const t = languages[language]
  const h = t.history
  const start = Date.parse(`${day.date}T00:00:00Z`)
  const date = new Date(start).toLocaleDateString(tag(language), { dateStyle: 'long', timeZone: 'UTC' })
  const clock = (seconds: number) => new Date(start + seconds * 1000).toLocaleTimeString(tag(language), { timeStyle: 'short' })
  const long = (seconds: number) => {
    const minutes = Math.max(1, Math.round(seconds / 60))
    return minutes < 60 ? `${minutes} ${h.min}` : `${Math.floor(minutes / 60)} ${h.hour} ${minutes % 60} ${h.min}`
  }
  const parts = daySpans(day.parts)
  const what = (p: Part, before?: Part) => {
    if (p.cause === 'incident' || p.cause === 'maintenance') return p.detail ? `${h.causes[p.cause]}: ${p.detail}` : h.causes[p.cause]
    if (p.cause === 'code') return `${h.causes.code} ${p.detail}`
    if (p.cause) return h.causes[p.cause as keyof typeof h.causes]
    return before && before.status !== 0 && look(p.status)?.builtin === 'up' ? h.recovered : ''
  }
  const uptime = dayUptime(day)
  return (
    <>
      <div className="flex h-7 items-center justify-between gap-3 whitespace-nowrap">
        <strong>{date}</strong>
        {big && <Button className="day-extra" type="button" aria-label={t.close} onClick={onClose}>✕</Button>}
      </div>
      {parts.length === 0 && <span className="text-slate-500">{h.noData}</span>}
      <ul className="day-items flex flex-col">
        {parts.map((p, i) => (
          <li key={p.from} className="grid grid-cols-[10px_1fr] gap-x-2.5" style={{ flex: `${p.to - p.from} 0 auto` }}>
            <span aria-hidden="true" className="day-seg" style={{ background: color(p.status) }} />
            <div className="day-text whitespace-nowrap tabular-nums">
              <div className={big ? 'font-semibold' : ''}>
                {p.from === 0 && p.to >= 86400 ? h.allDay : `${clock(p.from)} – ${clock(p.to)}`}
                {!big && parts.length === 1 && ` · ${name(p)}`}
              </div>
              {big && (
                <div className="day-extra">
                  <div>{name(p)}</div>
                  <div className="text-xs break-words text-slate-500">{[what(p, parts[i - 1]), long(p.to - p.from)].filter(Boolean).join(' · ')}</div>
                </div>
              )}
            </div>
          </li>
        ))}
      </ul>
      {big && uptime !== null && <div className="day-extra mt-1 text-xs text-slate-500">{h.uptime} {share(uptime)}</div>}
      {!big && parts.length > 0 && <div className="mt-1.5 text-xs whitespace-nowrap text-slate-500">{h.more}</div>}
    </>
  )
}
