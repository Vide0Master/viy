import { useState, type FormEvent, type ReactNode } from 'react'
import { ApiError, errorCode, request, type Effect, type ErrorCode, type Kind, type Status } from './api'
import { SortableList, useDragItem } from './Drag'
import { ConfirmButton, type Act } from './Groups'
import { GearIcon } from './Icons'
import { languages, type Language, type Strings } from './i18n'
import { newStatus } from './rules'
import { icons, StatusBadge, StatusIcon, statusName } from './StatusBadge'

type Props = { language: Language; statuses: Status[]; act: Act; onSaved: () => void }

export function Statuses({ language, statuses, act, onSaved }: Props) {
  const t = languages[language]
  const [open, setOpen] = useState<number>() // 0 is the new one
  // "No data" has no place in the priority list; the server keeps it last.
  const ranked = statuses.filter((s) => s.builtin !== 'nodata').map((s) => s.id)

  const editor = (status: Status) => (
    <StatusEditor language={language} status={status} onClose={() => setOpen(undefined)}
      onSaved={() => { setOpen(undefined); onSaved() }} />
  )

  const row = (s: Status, handle?: ReactNode) => (
    <>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        {handle}
        <span className="min-w-0 flex-1"><StatusBadge status={s} language={language} /></span>
        <button className="button-quiet ml-auto" aria-expanded={open === s.id} aria-label={`${t.settings}: ${statusName(s, language)}`}
          onClick={() => setOpen(open === s.id ? undefined : s.id)}><GearIcon /></button>
      </div>
      {open === s.id && (
        <>
          {editor(s)}
          {s.builtin !== 'down' && s.builtin !== 'up' && s.builtin !== 'nodata' && (
            <div className="flex flex-wrap">
              <ConfirmButton t={t} label={t.remove} question={t.removeStatus}
                onYes={() => { setOpen(undefined); void act(() => request('DELETE', `/api/statuses/${s.id}`)) }} />
            </div>
          )}
        </>
      )}
    </>
  )
  const nodata = statuses.find((s) => s.builtin === 'nodata')

  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-lg font-semibold">{t.statuses}</h2>
      <p className="text-sm text-slate-500">{t.statusHint}</p>
      <SortableList t={t} ids={ranked} className="divide-y divide-slate-200 rounded-md border border-slate-200"
        onOrder={(ids) => act(() => request('POST', '/api/order/statuses', { ids }))}>
        {(ids) => (
          <>
            {ids.map((id) => {
              const s = statuses.find((x) => x.id === id)
              return s && <StatusRow key={id} t={t} status={s} name={statusName(s, language)}>{(handle) => row(s, handle)}</StatusRow>
            })}
            {nodata && <li className="flex flex-col gap-3 px-3 py-3">{row(nodata)}</li>}
          </>
        )}
      </SortableList>
      {open === 0 ? editor(newStatus) : <button className="button-quiet self-start" onClick={() => setOpen(0)}>{t.addStatus}</button>}
    </section>
  )
}

function StatusRow({ t, status, name, children }: { t: Strings; status: Status; name: string; children: (handle: ReactNode) => ReactNode }) {
  const { setNodeRef, style, lifted, handle } = useDragItem(t, status.id, name)
  return <li ref={setNodeRef} style={style} className={`flex flex-col gap-3 px-3 py-3 ${lifted}`}>{children(handle)}</li>
}

function StatusEditor({ language, status, onClose, onSaved }: { language: Language; status: Status; onClose: () => void; onSaved: () => void }) {
  const t = languages[language]
  const [draft, setDraft] = useState(status)
  const [error, setError] = useState<{ code: ErrorCode; field: string }>()
  const [busy, setBusy] = useState(false)
  const set = (change: Partial<Status>) => {
    setError(undefined)
    setDraft((d) => ({ ...d, ...change }))
  }
  const setCondition = (change: Partial<Status['condition']>) => set({ condition: { ...draft.condition, ...change } })

  async function save(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError(undefined)
    try {
      if (draft.id) await request('PUT', `/api/statuses/${draft.id}`, draft)
      else await request('POST', '/api/statuses', draft)
      onSaved()
    } catch (err) {
      setError({ code: errorCode(err), field: err instanceof ApiError ? err.field : '' })
      setBusy(false)
    }
  }

  const hint = (field: keyof typeof t.fields) =>
    error?.field === field && <span role="alert" className="text-sm text-red-700">{t.fields[field]}</span>
  const label = 'flex min-w-0 flex-col gap-1 text-sm font-medium'

  return (
    <form onSubmit={save} noValidate className="flex flex-col gap-3 rounded-md bg-slate-50 p-3">
      <label className={label}>
        {t.serviceName}
        <input className="input font-normal" value={draft.name} maxLength={80} onChange={(e) => set({ name: e.target.value })}
          placeholder={draft.builtin ? t.statusNames[draft.builtin] : ''} />
        {draft.builtin && <span className="font-normal text-slate-500">{t.builtinNameHint}</span>}
        {hint('name')}
      </label>
      <details open={error?.field === 'translations' || undefined}>
        <summary className="cursor-pointer text-sm font-medium">{t.translations}</summary>
        {([['en', 'English'], ['uk', 'Українська'], ['ru', 'Русский']] as const).map(([code, name]) => (
          <label key={code} className={`${label} mt-2`}>
            {name}
            <input className="input font-normal" value={draft.translations?.[code] ?? ''} maxLength={80}
              onChange={(e) => set({ translations: { ...draft.translations, [code]: e.target.value } })} />
          </label>
        ))}
        {hint('translations')}
      </details>
      <fieldset className="flex flex-col gap-1">
        <legend className="text-sm font-medium">{t.icon}</legend>
        <div className="flex flex-wrap gap-1">
          {Object.keys(icons).map((icon) => (
            <label key={icon} className="cursor-pointer rounded-md border border-slate-300 bg-page p-1.5 has-checked:border-accent-ink has-checked:outline-2 has-checked:outline-accent-ink">
              <input type="radio" className="sr-only" aria-label={icon} checked={draft.icon === icon} onChange={() => set({ icon })} />
              <StatusIcon icon={icon} color={draft.color} />
            </label>
          ))}
        </div>
        {hint('icon')}
      </fieldset>
      <label className={label}>
        {t.color}
        <input type="color" className="h-10 w-20 cursor-pointer" value={draft.color} onChange={(e) => set({ color: e.target.value })} />
        {hint('color')}
      </label>
      {draft.builtin !== 'nodata' && (
        <>
          <label className={label}>
            {t.effect}
            <select className="input font-normal" value={draft.effect} onChange={(e) => set({ effect: e.target.value as Effect })}>
              {(['ok', 'degraded', 'outage'] as const).map((v) => <option key={v} value={v}>{t.effects[v]}</option>)}
            </select>
            {hint('effect')}
          </label>
          <label className={label}>
            {t.condition}
            <select className="input font-normal" value={draft.condition.kind} onChange={(e) => setCondition({ kind: e.target.value as Kind })}>
              {(['success', 'failure', 'slower', 'code', 'expiring'] as const).map((v) => <option key={v} value={v}>{t.kinds[v]}</option>)}
            </select>
          </label>
          {draft.condition.kind === 'slower' && (
            <label className={label}>
              {t.slowerThan}
              <input type="number" className="input font-normal" value={draft.condition.ms || ''} onChange={(e) => setCondition({ ms: Number(e.target.value) })} />
            </label>
          )}
          {draft.condition.kind === 'expiring' && (
            <label className={label}>
              {t.days}
              <input type="number" className="input font-normal" value={draft.condition.days || ''} placeholder="14" onChange={(e) => setCondition({ days: Number(e.target.value) })} />
            </label>
          )}
          {draft.condition.kind === 'code' && (
            <label className={label}>
              {t.codes}
              <input className="input font-normal" value={draft.condition.codes ?? ''} placeholder="403, 500-599" onChange={(e) => setCondition({ codes: e.target.value })} />
            </label>
          )}
          <label className={label}>
            {t.times}
            <input type="number" className="input font-normal" value={draft.condition.count || ''} onChange={(e) => setCondition({ count: Number(e.target.value) })} />
            {hint('condition')}
          </label>
        </>
      )}
      {error && <p role="alert" className="text-sm text-red-700">{t.errors[error.code]}</p>}
      <div className="flex flex-wrap gap-2">
        <button className="button" disabled={busy}>{t.save}</button>
        <button type="button" className="button-quiet" onClick={onClose}>{t.cancel}</button>
      </div>
    </form>
  )
}
