import { IconBrandDocker, IconServer } from '@tabler/icons-react'
import { useId, type ReactNode } from 'react'

/** The frame of every tab of the admin panel: a title with a line under it, the main action at the right, then the content. */
export function Tab({ title, hint, action, children }: { title: string; hint?: string; action?: ReactNode; children: ReactNode }) {
  return (
    <section className="flex min-w-0 flex-col gap-4">
      <div className="flex flex-wrap items-start justify-between gap-x-3 gap-y-2">
        <div className="min-w-0 flex-1">
          <h2 className="text-xl font-semibold break-words">{title}</h2>
          {hint && <p className="mt-0.5 text-sm text-slate-500">{hint}</p>}
        </div>
        {action && <div className="flex flex-wrap gap-2">{action}</div>}
      </div>
      {children}
    </section>
  )
}

/** A settings card: one subject, a title, fields, and its own save button at the bottom right. */
export function Panel({ title, hint, children }: { title: string; hint?: string; children: ReactNode }) {
  return (
    <section className="card flex flex-col gap-3 p-5">
      <div>
        <h3 className="text-base font-semibold">{title}</h3>
        {hint && <p className="mt-0.5 text-sm text-slate-500">{hint}</p>}
      </div>
      {children}
    </section>
  )
}

// Layered, each next one continuing the previous from under it: only the bottom right is rounded, and the previous plate's edge lies over it.
const plate = 'relative -ml-4 flex items-center gap-1.5 rounded-br-2xl border border-slate-300 py-[0.42rem] pr-[0.83rem] pl-[1.83rem]'

// [outline, light]: the tab has the colour's outline and a blurred spot of it inside, like the logo's light on a service plate.
const typeColor: Record<string, [string, string]> = {
  http: ['border-blue-600/60', 'bg-blue-600'], tcp: ['border-violet-600/60', 'bg-violet-600'], ping: ['border-green-600/60', 'bg-green-600'],
  tls: ['border-amber-600/60', 'bg-amber-600'], dns: ['border-teal-600/60', 'bg-teal-600'], docker: ['border-sky-600/60', 'bg-sky-600'],
}

export const checkTypes = ['http', 'tcp', 'tls', 'dns', 'ping', 'docker'] as const

/** Makes the plates editable: the tab and the agent choose from a list, the target is typed (a Docker one is also offered the agent's containers). */
export type EditChips = {
  agents: string[]
  containers: string[]
  noAgent: string
  placeholder: string
  labels: { type: string; target: string; agent: string }
  changed?: { type?: boolean; target?: boolean; agent?: boolean }
  onType: (type: string) => void
  onTarget: (target: string) => void
  onAgent: (agent: string) => void
}

// What can be pressed lights up under the pointer and while it has the focus.
const live = 'cursor-pointer transition'
// The plate's own colour, mixed with the accent, so that it stays solid under the ones it lies over.
const lit = { card: 'hover:bg-[color-mix(in_srgb,var(--color-accent)_22%,var(--color-card))] focus-within:bg-[color-mix(in_srgb,var(--color-accent)_22%,var(--color-card))]', plate: 'hover:bg-[color-mix(in_srgb,var(--color-accent)_22%,var(--color-slate-100))] focus-within:bg-[color-mix(in_srgb,var(--color-accent)_22%,var(--color-slate-100))]', agent: 'hover:bg-[color-mix(in_srgb,var(--color-accent)_22%,var(--color-slate-200))] focus-within:bg-[color-mix(in_srgb,var(--color-accent)_22%,var(--color-slate-200))]' }

// An invisible select lies over the plate: a click anywhere on it opens the list.
const cover = 'absolute inset-0 size-full cursor-pointer opacity-0'

/**
 * What a check is, left to right: its kind (a coloured tab by type), what it looks at (a container has its own icon), the agent that runs it.
 * `corner` pulls the tab into the top left corner of a card with that padding, e.g. '-mt-4 -ml-4'; the card must clip (overflow-hidden).
 * With `edit` the plates are controls.
 */
export function CheckChips({ type, target, agent, corner = '', edit }: { type: string; target: string; agent?: string; corner?: string; edit?: EditChips }) {
  const list = useId()
  const [line, light] = typeColor[type] ?? ['border-slate-500/60', 'bg-slate-500']
  const mark = (on?: boolean, plain = '') => (on ? 'border-accent!' : plain)
  return (
    <span className={`flex min-w-0 items-stretch ${corner}`}>
      <label style={{ zIndex: 3 }} className={`relative flex flex-none items-center overflow-hidden rounded-tl-2xl rounded-br-2xl border bg-card px-[0.83rem] py-[0.42rem] text-xs font-semibold tracking-wide uppercase ${mark(edit?.changed?.type, line)} ${edit ? `${live} ${lit.card}` : ''}`}>
        <span aria-hidden="true" className={`absolute top-1/2 -left-6 size-16 -translate-y-1/2 rounded-full opacity-50 blur-xl ${light}`} />
        <span className="relative">{type}</span>
        {edit && (
          <select className={cover} aria-label={edit.labels.type} value={type} onChange={(e) => edit.onType(e.target.value)}>
            {checkTypes.map((x) => <option key={x} value={x}>{x.toUpperCase()}</option>)}
          </select>
        )}
      </label>
      <span style={{ zIndex: 2 }} className={`${plate} min-w-0 bg-slate-100 font-mono text-sm ${mark(edit?.changed?.target)} ${edit ? `transition ${lit.plate}` : ''}`}>
        {type === 'docker' && <IconBrandDocker aria-hidden="true" className="size-4 flex-none" />}
        {edit ? (
          <>
            <input className="min-w-0 bg-transparent outline-none" style={{ width: `${Math.max(12, target.length + 1)}ch` }} maxLength={2000} value={target}
              aria-label={edit.labels.target} placeholder={edit.placeholder} autoComplete="off" list={type === 'docker' ? list : undefined}
              onChange={(e) => edit.onTarget(e.target.value)} />
            {type === 'docker' && <datalist id={list}>{edit.containers.map((n) => <option key={n} value={n} />)}</datalist>}
          </>
        ) : <span className="truncate">{target}</span>}
      </span>
      {(agent || edit) && (
        <label style={{ zIndex: 1 }} className={`${plate} flex-none bg-slate-200 text-sm text-slate-500 ${mark(edit?.changed?.agent)} ${edit ? `${live} ${lit.agent}` : ''}`}>
          <IconServer aria-hidden="true" className="size-4 flex-none" />{agent || edit?.noAgent}
          {edit && (
            <select className={cover} aria-label={edit.labels.agent} value={agent ?? ''} onChange={(e) => edit.onAgent(e.target.value)}>
              <option value="">{edit.noAgent}</option>
              {edit.agents.map((a) => <option key={a} value={a}>{a}</option>)}
            </select>
          )}
        </label>
      )}
    </span>
  )
}
