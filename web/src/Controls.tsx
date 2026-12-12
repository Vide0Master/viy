import { useId, useLayoutEffect, useRef, useState, type ComponentProps, type InputHTMLAttributes, type ReactNode } from 'react'
import { Link } from 'react-router'
import { fromLocalInput, hexToHsl, hslToHex, monthDays, toLocalInput } from './rules'
import { tag } from './clock'

/** The highlight of the chosen item: a layer of its own under the words, so only it travels. Put `mark` inside `box`, which must be positioned. */
export function useMark<E extends HTMLElement>(chosen: string, deps: unknown[]) {
  const box = useRef<E>(null)
  const mark = useRef<HTMLSpanElement>(null)
  useLayoutEffect(() => {
    const put = () => {
      const on = box.current!.querySelector<HTMLElement>(chosen)
      const m = mark.current!
      m.hidden = !on
      if (!on) return
      Object.assign(m.style, { translate: `${on.offsetLeft}px ${on.offsetTop}px`, width: `${on.offsetWidth}px`, height: `${on.offsetHeight}px` })
      // It appears where it belongs, and only later moves.
      void m.offsetWidth
      m.dataset.placed = ''
    }
    put()
    const resized = new ResizeObserver(put)
    resized.observe(box.current!)
    return () => resized.disconnect()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [chosen, ...deps])
  return { box, mark }
}

const looks = { primary: 'button', quiet: 'button-quiet', remove: 'button-remove', danger: 'button-danger' }

/**
 * The one button. Size, font and spacing come from here; a caller adds only layout (`self-start`, `ml-auto`).
 * `to` makes it a link to a route, `href` a plain link.
 */
export function Button({ variant = 'quiet', icon, to, href, className = '', children, ...rest }:
  { variant?: keyof typeof looks; icon?: ReactNode; to?: string; href?: string; download?: boolean } & ComponentProps<'button'>) {
  const cls = `${looks[variant]} inline-flex items-center justify-center gap-1.5 ${className}`.trim()
  const inside = <>{icon}{children}</>
  if (to) return <Link className={cls} to={to} onClick={rest.onClick as ComponentProps<typeof Link>['onClick']}>{inside}</Link>
  if (href) return <a className={cls} href={href} {...(rest as ComponentProps<'a'>)}>{inside}</a>
  return <button className={cls} {...rest}>{inside}</button>
}

/**
 * A dropdown looks like a quiet button with an arrow on the right (the arrow is drawn by `select::picker-icon`, the menu by the
 * rules in `index.css`). It is a native select, so keyboards and phones keep working. `w-full` in a form, nothing in a row of buttons. It does not shrink when pressed like a button: its menu is part of it and would shrink too.
 */
export function Select({ className = '', children, onMouseDown, onKeyDown, ...rest }: ComponentProps<'select'>) {
  // The browser opens the menu above the list when there is no room below; the animation has to know, to rise and not fall.
  const where = (e: { currentTarget: HTMLSelectElement }) => {
    const s = e.currentTarget, r = s.getBoundingClientRect(), need = s.options.length * 36 + 16
    if (r.bottom + need > window.innerHeight && r.top > window.innerHeight - r.bottom) s.dataset.up = ''
    else delete s.dataset.up
  }
  return <select onMouseDown={(e) => { where(e); onMouseDown?.(e) }} onKeyDown={(e) => { where(e); onKeyDown?.(e) }} className={`button-quiet flex items-center gap-1.5 border-0 text-left active:!scale-100 ${className}`.trim()} {...rest}>{children}</select>
}

/** A lone icon on a 32 px square. "fill" has the quiet button's backing; "ghost" has none, as a pencil beside a text should. */
export function IconButton({ icon, label, look = 'ghost', danger, className = '', ...rest }:
  { icon: ReactNode; label: string; look?: 'fill' | 'ghost'; danger?: boolean } & ComponentProps<'button'>) {
  const ghost = `grid size-8 shrink-0 cursor-pointer place-items-center rounded-full text-slate-500 transition ${danger ? 'hover:bg-red-600/12 hover:text-red-700' : 'hover:bg-slate-500/15 hover:text-accent-ink'}`
  return <button type="button" className={`${look === 'fill' ? 'button-icon' : ghost} ${className}`.trim()} aria-label={label} title={label} {...rest}>{icon}</button>
}

/** What an item of a row of choices (`Segmented`) and a tab of the side panel share: the size and the font. */
export const segmentItem = 'rounded-full px-3 py-1.5 text-sm font-medium whitespace-nowrap'

export const markClass = 'tab-mark absolute top-0 left-0 rounded-full bg-accent shadow-sm'

/** A choice of a few, all in sight. */
export function Segmented<T extends string>({ label, value, options, onChange }:
  { label: string; value: T; options: [T, string][]; onChange: (v: T) => void }) {
  const { box, mark } = useMark<HTMLDivElement>('[aria-pressed="true"]', [value, options.length])
  return (
    <div ref={box} role="group" aria-label={label} className="relative inline-flex max-w-full flex-wrap gap-1 self-start rounded-3xl bg-slate-500/12 p-1">
      <span ref={mark} aria-hidden="true" className={markClass} />
      {options.map(([v, text]) => (
        <button key={v} type="button" aria-pressed={v === value} onClick={() => onChange(v)}
          className={`relative cursor-pointer ${segmentItem} transition hover:bg-slate-500/10 aria-pressed:text-on-accent aria-pressed:hover:bg-transparent`}>{text}</button>
      ))}
    </div>
  )
}

/** A number with buttons beside it. The keyboard has the arrow keys, so the buttons are for pointers only. */
export function NumberField({ className = '', ...props }: InputHTMLAttributes<HTMLInputElement>) {
  const input = useRef<HTMLInputElement>(null)
  const nudge = (by: number) => {
    const el = input.current!
    if (el.disabled) return
    const next = Number(el.value || el.placeholder || 0) + by
    const low = Number(el.min || 0)
    const high = el.max ? Number(el.max) : Infinity
    // React hears a change only through the element's own setter and an input event.
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(el, String(Math.max(low, Math.min(high, next))))
    el.dispatchEvent(new Event('input', { bubbles: true }))
  }
  const button = (by: number, sign: string, place: string) => (
    <button type="button" tabIndex={-1} aria-hidden="true" onClick={() => nudge(by)}
      className={`${place} w-9 shrink-0 cursor-pointer text-lg text-slate-500 hover:bg-slate-500/15`}>{sign}</button>
  )
  return (
    <span className="flex min-w-0 overflow-hidden rounded-xl border border-slate-300 bg-card focus-within:border-accent-ink focus-within:outline-2 focus-within:outline-accent-ink">
      {/* The input comes first, so that a label around the field names it and not a button. */}
      <input ref={input} type="number" {...props} className={`order-2 w-full min-w-0 bg-transparent px-2 py-2 text-center outline-none ${className}`} />
      {button(-1, '−', 'order-1')}
      {button(1, '+', 'order-3')}
    </span>
  )
}

const swatches = ['#e5484d', '#f76b15', '#d99a00', '#2fbf71', '#12a594', '#2a78d6', '#1447e6', '#7c3aed', '#db2777', '#64748b']

export function ColorField({ label, value, onChange }: { label: string; value: string; onChange: (hex: string) => void }) {
  const id = useId()
  // Kept apart from the colour: a grey has no hue to read back.
  const [own, setOwn] = useState<{ hex: string; hsl: [number, number, number] }>()
  const [typed, setTyped] = useState<string>()
  const hsl = own?.hex === value ? own.hsl : hexToHsl(value)
  const slide = (i: number, v: number) => {
    const next: [number, number, number] = [...hsl]
    next[i] = v
    const hex = hslToHex(...next)
    setOwn({ hex, hsl: next })
    onChange(hex)
  }
  const [h, s, l] = hsl
  const tracks = [
    { name: 'H', max: 360, track: [0, 60, 120, 180, 240, 300, 360].map((x) => hslToHex(x % 360, 100, 50)) },
    { name: 'S', max: 100, track: [hslToHex(h, 0, l), hslToHex(h, 100, l)] },
    { name: 'L', max: 100, track: ['#000000', hslToHex(h, s, 50), '#ffffff'] },
  ]
  return (
    <>
      <button type="button" popoverTarget={id} aria-label={`${label}: ${value}`} className="h-10 w-20 cursor-pointer self-start rounded-xl ring-1 ring-slate-500/30" style={{ background: value }} />
      <div id={id} popover="auto" className="picker w-72">
        <div className="flex flex-col gap-3">
          <strong className="text-sm">{label}</strong>
          <div className="grid grid-cols-5 gap-2">
            {swatches.map((hex) => (
              <button key={hex} type="button" aria-label={hex} aria-pressed={hex === value} onClick={() => onChange(hex)}
                className="aspect-square cursor-pointer rounded-full ring-offset-2 ring-offset-card aria-pressed:ring-2 aria-pressed:ring-accent-ink" style={{ background: hex }} />
            ))}
          </div>
          {tracks.map((x, i) => (
            <input key={x.name} type="range" aria-label={x.name} min={0} max={x.max} value={hsl[i]} onChange={(e) => slide(i, Number(e.target.value))}
              style={{ background: `linear-gradient(to right, ${x.track.join(', ')})` }} />
          ))}
          <input className="input text-center font-mono" aria-label={`${label}: HEX`} maxLength={7} value={typed ?? value}
            onChange={(e) => {
              setTyped(e.target.value)
              if (/^#[0-9a-f]{6}$/i.test(e.target.value)) onChange(e.target.value.toLowerCase())
            }}
            onBlur={() => setTyped(undefined)}
            // Enter would save the form around the picker.
            onKeyDown={(e) => { if (e.key === 'Enter') e.preventDefault() }} />
        </div>
      </div>
    </>
  )
}

/** A date and a time, sent with its form under "name" as "2026-12-07T14:00", empty when unset. */
export function DateTimeField({ name, label, language, initial, done, clear }:
  { name: string; label: string; language: string; initial: number; done: string; clear: string }) {
  const id = useId()
  const [value, setValue] = useState(() => toLocalInput(initial))
  const date = value ? new Date(fromLocalInput(value) * 1000) : undefined
  const [shown, setShown] = useState(() => { const d = date ?? new Date(); return { year: d.getFullYear(), month: d.getMonth() } })
  const set = (day: Date, hours = date?.getHours() ?? 12, minutes = date?.getMinutes() ?? 0) =>
    setValue(toLocalInput(Math.floor(new Date(day.getFullYear(), day.getMonth(), day.getDate(), hours, minutes).getTime() / 1000)))
  const move = (by: number) => {
    const d = new Date(shown.year, shown.month + by, 1)
    setShown({ year: d.getFullYear(), month: d.getMonth() })
  }
  const isChosen = (day: number) => date?.getFullYear() === shown.year && date.getMonth() === shown.month && date.getDate() === day
  const time = (aria: string, v: number, max: number, change: (n: number) => void) => (
    <span className="w-28">
      <NumberField aria-label={`${label}: ${aria}`} min={0} max={max} disabled={!date} value={date ? v : ''} onChange={(e) => change(Math.max(0, Math.min(max, Number(e.target.value))))}
        onKeyDown={(e) => { if (e.key === 'Enter') e.preventDefault() }} />
    </span>
  )
  return (
    <div className="flex flex-col gap-1">
      <span aria-hidden="true">{label}</span>
      <input type="hidden" name={name} value={value} />
      <button type="button" popoverTarget={id} aria-label={label} className="input min-w-52 cursor-pointer text-left">
        {date ? date.toLocaleString(tag(language), { dateStyle: 'medium', timeStyle: 'short' }) : '—'}
      </button>
      <div id={id} popover="auto" className="picker w-80">
        <div className="flex flex-col gap-3">
          <div className="flex items-center gap-2">
            <button type="button" className="button-quiet" aria-label="←" onClick={() => move(-1)}>‹</button>
            <strong className="flex-1 text-center first-letter:uppercase">{new Date(shown.year, shown.month).toLocaleDateString(tag(language), { month: 'long', year: 'numeric' })}</strong>
            <button type="button" className="button-quiet" aria-label="→" onClick={() => move(1)}>›</button>
          </div>
          <div className="grid grid-cols-7 gap-0.5 text-center text-sm">
            {/* 4 January 2027 is a Monday. */}
            {[4, 5, 6, 7, 8, 9, 10].map((d) => <span key={d} className="text-xs text-slate-500">{new Date(2027, 0, d).toLocaleDateString(tag(language), { weekday: 'short' })}</span>)}
            {monthDays(shown.year, shown.month).map((day, i) => day === 0
              ? <span key={`blank${i}`} />
              : (
                <button key={day} type="button" aria-pressed={isChosen(day)} onClick={() => set(new Date(shown.year, shown.month, day))}
                  className="aspect-square cursor-pointer rounded-full tabular-nums hover:bg-slate-500/15 aria-pressed:bg-accent aria-pressed:font-semibold aria-pressed:text-on-accent">{day}</button>
              ))}
          </div>
          <div className="flex items-center justify-center gap-2">
            {time('h', date?.getHours() ?? 0, 23, (n) => set(date!, n))}
            <span>:</span>
            {time('min', date?.getMinutes() ?? 0, 59, (n) => set(date!, date!.getHours(), n))}
          </div>
          <div className="flex justify-between">
            <button type="button" className="button-quiet" onClick={() => setValue('')}>{clear}</button>
            <button type="button" className="button" popoverTarget={id} popoverTargetAction="hide">{done}</button>
          </div>
        </div>
      </div>
    </div>
  )
}
