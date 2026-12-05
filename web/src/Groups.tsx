import { useState, type FormEvent } from 'react'
import { request, type Group } from './api'
import type { Strings } from './i18n'

export type Act = (action: () => Promise<unknown>) => Promise<void>

/** A delete button that asks first. */
export function ConfirmButton({ t, label, question, onYes }: { t: Strings; label: string; question: string; onYes: () => void }) {
  const [asking, setAsking] = useState(false)
  if (!asking) return <button type="button" className="button-quiet" onClick={() => setAsking(true)}>{label}</button>
  return (
    <span className="flex basis-full flex-wrap items-center gap-2">
      <span className="text-sm">{question}</span>
      <button type="button" className="button-danger" onClick={() => { setAsking(false); onYes() }}>{t.removeYes}</button>
      <button type="button" className="button-quiet" onClick={() => setAsking(false)}>{t.cancel}</button>
    </span>
  )
}

export function Arrows({ t, name, first, last, onMove }: { t: Strings; name: string; first: boolean; last: boolean; onMove: (by: -1 | 1) => void }) {
  return (
    <span className="flex gap-1">
      <button type="button" className="button-quiet" disabled={first} aria-label={`${t.moveUp}: ${name}`} onClick={() => onMove(-1)}>↑</button>
      <button type="button" className="button-quiet" disabled={last} aria-label={`${t.moveDown}: ${name}`} onClick={() => onMove(1)}>↓</button>
    </span>
  )
}

/** The ids with the items at two positions exchanged. */
export function swapped(ids: number[], a: number, b: number) {
  const out = [...ids]
  ;[out[a], out[b]] = [out[b], out[a]]
  return out
}

export function Groups({ t, groups, act }: { t: Strings; groups: Group[]; act: Act }) {
  const move = (i: number, by: number) =>
    act(() => request('POST', '/api/order/groups', { ids: swapped(groups.map((g) => g.id), i, i + by) }))

  function add(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = e.currentTarget
    const name = String(new FormData(form).get('name'))
    void act(async () => {
      await request('POST', '/api/groups', { name })
      form.reset()
    })
  }

  function rename(e: FormEvent<HTMLFormElement>, id: number) {
    e.preventDefault()
    const name = String(new FormData(e.currentTarget).get('name'))
    void act(() => request('PUT', `/api/groups/${id}`, { name }))
  }

  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-lg font-semibold">{t.groups}</h2>
      {groups.map((g, i) => (
        <div key={g.id} className="flex flex-wrap items-center gap-2">
          <form className="flex min-w-0 flex-1 basis-full gap-2 sm:basis-0" onSubmit={(e) => rename(e, g.id)}>
            <input key={g.name} name="name" className="input min-w-0 flex-1" defaultValue={g.name} required maxLength={80} aria-label={t.groupName} />
            <button className="button-quiet">{t.save}</button>
          </form>
          <Arrows t={t} name={g.name} first={i === 0} last={i === groups.length - 1} onMove={(by) => void move(i, by)} />
          <ConfirmButton t={t} label={t.remove} question={t.removeGroup} onYes={() => void act(() => request('DELETE', `/api/groups/${g.id}`))} />
        </div>
      ))}
      <form onSubmit={add} className="flex flex-wrap gap-2">
        <input name="name" className="input min-w-0 flex-1" required maxLength={80} placeholder={t.groupName} aria-label={t.groupName} />
        <button className="button">{t.addGroup}</button>
      </form>
    </section>
  )
}
