import { useState, type FormEvent, type ReactNode } from 'react'
import { ApiError, errorCode, request, type ErrorCode, type Group, type Status } from './api'
import { languages, type Language, type Strings } from './i18n'
import { statusName } from './StatusBadge'

export type Act = (action: () => Promise<unknown>) => Promise<void>

/** A button that asks first; it deletes unless `yes` words something else. */
export function ConfirmButton({ t, label, question, onYes, icon, yes }: { t: Strings; label: string; question: string; onYes: () => void; icon?: ReactNode; yes?: string }) {
  const [asking, setAsking] = useState(false)
  if (!asking && icon) return (
    <button type="button" className="shrink-0 cursor-pointer rounded-full p-1.5 text-slate-500 transition hover:bg-red-600/12 hover:text-red-700" aria-label={label} title={label} onClick={() => setAsking(true)}>{icon}</button>
  )
  if (!asking) return <button type="button" className={label === t.remove ? 'button-remove' : 'button-quiet'} onClick={() => setAsking(true)}>{label}</button>
  return (
    <span className="flex basis-full flex-wrap items-center gap-2">
      <span className="text-sm">{question}</span>
      <button type="button" className={yes ? 'button' : 'button-danger'} onClick={() => { setAsking(false); onYes() }}>{yes ?? t.removeYes}</button>
      <button type="button" className="button-quiet" onClick={() => setAsking(false)}>{t.cancel}</button>
    </span>
  )
}

/** The name of a group and how the public page first shows it. */
export function GroupPanel({ language, group, statuses, act, onClose, onSaved }:
  { language: Language; group: Group; statuses: Status[]; act: Act; onClose: () => void; onSaved: () => void }) {
  const t = languages[language]
  const [draft, setDraft] = useState(group)
  const [error, setError] = useState<{ code: ErrorCode; field: string }>()
  const ranked = statuses.filter((s) => s.builtin !== 'nodata' && s.builtin !== 'maintenance')
  const set = (change: Partial<Group>) => {
    setError(undefined)
    setDraft((d) => ({ ...d, ...change }))
  }

  function show(display: Group['display']) {
    // "Operational" to start with: any trouble then opens the group.
    const usual = ranked.find((s) => s.builtin === 'up') ?? ranked[0]
    set({ display, worseThan: display === 'worse' ? draft.worseThan || usual.id : 0 })
  }

  async function save(e: FormEvent) {
    e.preventDefault()
    try {
      if (draft.id) await request('PUT', `/api/groups/${draft.id}`, draft)
      else await request('POST', '/api/groups', draft)
      onSaved()
    } catch (err) {
      setError({ code: errorCode(err), field: err instanceof ApiError ? err.field : '' })
    }
  }

  return (
    <form onSubmit={save} noValidate className="flex flex-col gap-3 border-b border-slate-200 p-3 text-sm">
      <label className="flex flex-col gap-1">
        {t.groupName}
        <input className="input" maxLength={80} autoFocus value={draft.name} onChange={(e) => set({ name: e.target.value })} />
      </label>
      <label className="flex flex-col gap-1">
        {t.groupDisplay}
        <select className="input" value={draft.display} onChange={(e) => show(e.target.value as Group['display'])}>
          <option value="expanded">{t.displays.expanded}</option>
          <option value="collapsed">{t.displays.collapsed}</option>
          <option value="worse">{t.displays.worse}</option>
        </select>
      </label>
      {draft.display === 'worse' && (
        <label className="flex flex-col gap-1">
          {t.worseThan}
          <select className="input" value={draft.worseThan} onChange={(e) => set({ worseThan: Number(e.target.value) })}>
            {ranked.map((s) => <option key={s.id} value={s.id}>{statusName(s, language)}</option>)}
          </select>
        </label>
      )}
      {error && <p role="alert" className="text-red-700">{t.errors[error.code]}{error.field === 'name' ? `: ${t.groupName}` : ''}</p>}
      <div className="flex flex-wrap gap-2">
        <button className="button">{t.save}</button>
        <button type="button" className="button-quiet" onClick={onClose}>{t.cancel}</button>
        {draft.id > 0 && (
          <ConfirmButton t={t} label={t.remove} question={t.removeGroup}
            onYes={() => { onClose(); void act(() => request('DELETE', `/api/groups/${draft.id}`)) }} />
        )}
      </div>
    </form>
  )
}
