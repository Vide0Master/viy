import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { ApiError, errorCode, request, type AdminIncidents, type Affected, type Maintenance, type PublicIncident, type PublicMaintenance, type Service, type Stage, type Status } from './api'
import { DateTimeField } from './Controls'
import { Follow, type Ways } from './Follow'
import { ConfirmButton } from './Groups'
import { languages, type Language, type Strings } from './i18n'
import { duration, fromLocalInput, named } from './rules'
import { ServiceChips } from './ServiceArt'
import { statusName } from './StatusBadge'

// How long before its start maintenance may be announced on the main page, in seconds.
const leads = [3600, 6 * 3600, 86400, 3 * 86400, 7 * 86400]
const stages: Stage[] = ['investigating', 'identified', 'monitoring', 'resolved']
const when = (ms: number, language: Language) => new Date(ms).toLocaleString(language, { dateStyle: 'medium', timeStyle: 'short' })

/** The time now, refreshed often enough for a count of minutes. */
function useNow(): number {
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 15000)
    return () => clearInterval(timer)
  }, [])
  return now
}

/** A title with what the clock says about it at the other side. */
function NoticeHead({ title, label, time }: { title: string; label?: string; time?: string }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
      <h3 className="text-base font-semibold break-words">{title}</h3>
      {label && (
        <span className="flex items-baseline gap-1.5 rounded-full bg-card px-3 py-1 shadow-sm">
          <span className="text-xs text-slate-500">{label}</span>
          <strong className="text-sm tabular-nums">{time}</strong>
        </span>
      )}
    </div>
  )
}

export function IncidentCard({ incident, language, follow, amend }:
  { incident: PublicIncident; language: Language; follow?: Ways; amend?: (u: PublicIncident['updates'][number]) => ReactNode }) {
  const t = languages[language]
  const now = useNow()
  const open = incident.updates[0].stage !== 'resolved'
  // Updates come newest first, so the last one began it.
  const began = incident.updates[incident.updates.length - 1].at
  return (
    <article className={`flex flex-col gap-3 rounded-xl border px-4 py-3 ${open ? 'border-orange-300 bg-orange-50' : 'border-transparent bg-card shadow-sm'}`}>
      <NoticeHead title={incident.title} label={open ? t.incidents.lasting : t.incidents.lasted}
        time={duration((open ? now : incident.updates[0].at) - began, t.incidents.units)} />
      <ServiceChips services={incident.services} language={language} />
      <ol className="flex flex-col gap-2">
        {incident.updates.map((u, i) => (
          // The newest says how things are; the earlier ones step back.
          <li key={i} className={`rounded-lg px-3 py-2 break-words ${i === 0 ? 'bg-card shadow-sm' : 'bg-card/45'}`}>
            <div className="flex flex-wrap items-baseline justify-between gap-x-3 text-xs">
              <span className="font-semibold tracking-wide uppercase">{t.incidents.stages[u.stage]}</span>
              <time className="text-slate-500 tabular-nums" dateTime={new Date(u.at).toISOString()}>{when(u.at, language)}</time>
            </div>
            {u.text && <p className={`mt-1 whitespace-pre-line ${i === 0 ? '' : 'text-sm text-slate-600'}`}>{u.text}</p>}
            {amend && <div className="mt-1">{amend(u)}</div>}
          </li>
        ))}
      </ol>
      {follow && open && <Follow kind="incident" id={incident.id} ways={follow} language={language} />}
    </article>
  )
}

function MaintenanceNotice({ maintenance: m, language, follow }: { maintenance: PublicMaintenance; language: Language; follow?: Ways }) {
  const t = languages[language]
  const now = useNow()
  const ongoing = m.start <= now
  const until = ongoing ? m.end : m.start
  return (
    <article className="flex flex-col gap-3 rounded-xl border border-blue-300 bg-blue-50 px-4 py-3">
      <NoticeHead title={m.title || (ongoing ? t.incidents.ongoing : t.incidents.planned)}
        label={until ? (ongoing ? t.incidents.left : t.incidents.startsIn) : undefined} time={duration(until - now, t.incidents.units)} />
      {m.title && <p className="-mt-2 text-xs text-slate-500">{ongoing ? t.incidents.ongoing : t.incidents.planned}</p>}
      <div className="rounded-lg bg-card px-3 py-2 shadow-sm">
        <p className="break-words whitespace-pre-line">{m.description}</p>
        {m.message && <p className="mt-1 font-medium break-words whitespace-pre-line">{m.message}</p>}
        <p className="mt-1 text-xs text-slate-500 tabular-nums">
          {when(m.start, language)} – {m.end ? when(m.end, language) : t.incidents.untilFinished}
          {m.extended && <span className="font-medium text-orange-700"> · {t.incidents.extended}</span>}
        </p>
        {ongoing && m.end > 0 && (
          <progress className="mt-2 block h-1.5 w-full" max={m.end - m.start} value={now - m.start} aria-label={t.incidents.left} />
        )}
      </div>
      <ServiceChips services={m.services} language={language} />
      {follow && <Follow kind="maintenance" id={m.id} ways={follow} language={language} />}
    </article>
  )
}

/** What is wrong or announced right now. */
export function Notices({ language, incidents, maintenance, follow }: { language: Language; incidents: PublicIncident[]; maintenance: PublicMaintenance[]; follow?: Ways }) {
  return (
    <>
      {incidents.map((i) => <IncidentCard key={i.id} incident={i} language={language} follow={follow} />)}
      {maintenance.map((m) => <MaintenanceNotice key={m.id} maintenance={m} language={language} follow={follow} />)}
    </>
  )
}

/** A form folded under its title; it closes and empties once the server has taken it. */
function FoldedForm({ t, title, send, children }: { t: Strings; title: string; send: (data: FormData) => Promise<unknown>; children: ReactNode }) {
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = e.currentTarget
    setError(undefined)
    setBusy(true)
    try {
      await send(new FormData(form))
      form.reset()
      form.closest('details')!.open = false
    } catch (err) {
      const field = err instanceof ApiError && err.code === 'invalid' ? err.field : ''
      setError(field ? `${t.errors.invalid}: ${(t.incidents.fields as Record<string, string>)[field] ?? t.fields.other}` : t.errors[errorCode(err)])
    }
    setBusy(false)
  }
  return (
    <details className="text-sm">
      <summary className="button-quiet inline-block">{title}</summary>
      <form onSubmit={submit} noValidate className="mt-2 flex flex-col gap-3">
        {children}
        {error && <p role="alert" className="text-red-700">{error}</p>}
        <button className="button self-start" disabled={busy}>{t.save}</button>
      </form>
    </details>
  )
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return <label className="flex flex-col gap-1">{label}{children}</label>
}

type PickerProps = { language: Language; services: Service[]; statuses: Status[]; chosen?: Affected[]; maintenance?: boolean }

/** Which services are affected and what each of them shows meanwhile. */
function ServicePicker({ language, services, statuses, chosen = [], maintenance }: PickerProps) {
  const t = languages[language]
  const usual = maintenance ? (statuses.find((s) => s.builtin === 'maintenance')?.id ?? 0) : 0
  const offered = statuses.filter((s) => s.builtin !== 'nodata' && (maintenance || s.builtin !== 'maintenance'))
  return (
    <fieldset className="flex flex-col gap-1">
      <legend className="mb-1">{t.incidents.services}</legend>
      {services.map((s) => {
        const own = chosen.find((c) => c.id === s.id)
        return (
          <div key={s.id} className="flex min-h-10 flex-wrap items-center gap-x-3 gap-y-1 [&:not(:has(input:checked))_select]:invisible">
            <label className="flex min-w-40 items-center gap-1.5 break-all">
              <input type="checkbox" name="services" value={s.id} defaultChecked={!!own} />
              {named(s, language)}
            </label>
            <select name={`status-${s.id}`} className="input w-auto" aria-label={`${named(s, language)}: ${t.incidents.status}`} defaultValue={own?.status || usual}>
              {!maintenance && <option value={0}>{t.incidents.byChecks}</option>}
              {offered.map((x) => <option key={x.id} value={x.id}>{statusName(x, language)}</option>)}
            </select>
          </div>
        )
      })}
    </fieldset>
  )
}

const picked = (data: FormData): Affected[] => data.getAll('services').map((id) => ({ id: Number(id), status: Number(data.get(`status-${id}`)) }))

function UpdateFields({ t, stage }: { t: Strings; stage: Stage }) {
  return (
    <>
      <Field label={t.incidents.stage}>
        <select name="stage" className="input" defaultValue={stage}>
          {stages.map((s) => <option key={s} value={s}>{t.incidents.stages[s]}</option>)}
        </select>
      </Field>
      <Field label={t.incidents.text}><textarea name="text" className="input" rows={3} maxLength={2000} /></Field>
    </>
  )
}

function TitleField({ t, value }: { t: Strings; value?: string }) {
  return <Field label={t.incidents.name}><input name="title" className="input" maxLength={80} defaultValue={value} /></Field>
}

function MaintenanceFields({ value, ...picker }: PickerProps & { value?: Maintenance }) {
  const t = languages[picker.language]
  const calendar = { language: picker.language, done: t.files.done, clear: t.files.clear }
  // A new window starts on the coming hour and lasts one.
  const [next] = useState(() => Math.ceil(Date.now() / 3600_000) * 3600)
  const [rows, setRows] = useState(() => (value ? value.deadlines : [{ at: next + 3600, message: '' }]).map((d, key) => ({ ...d, key })))
  return (
    <>
      <TitleField t={t} value={value?.title} />
      <Field label={t.incidents.description}><textarea name="description" className="input" rows={3} maxLength={2000} defaultValue={value?.description} /></Field>
      <DateTimeField {...calendar} name="start" label={t.incidents.start} initial={value?.start ?? next} />
      <fieldset className="flex flex-col gap-2">
        <legend className="mb-1">{t.incidents.deadlines}</legend>
        <p className="text-slate-500">{t.incidents.deadlinesHint}</p>
        {rows.map((d, i) => (
          <div key={d.key} className="flex flex-wrap items-end gap-2">
            <DateTimeField {...calendar} name="deadlineAt" label={t.incidents.deadlineAt} initial={d.at} />
            {/* The first deadline has nothing before it that could pass. */}
            <label className={`min-w-48 flex-1 flex-col gap-1 ${i ? 'flex' : 'hidden'}`}>
              {t.incidents.message}
              <input name="deadlineMessage" className="input" maxLength={2000} defaultValue={d.message} />
            </label>
            <button type="button" className="button-quiet" aria-label={t.incidents.removeDeadline} onClick={() => setRows(rows.filter((x) => x.key !== d.key))}>✕</button>
          </div>
        ))}
        {rows.length < 10 && (
          <button type="button" className="button-quiet self-start" onClick={() => setRows([...rows, { at: 0, message: '', key: Math.max(-1, ...rows.map((x) => x.key)) + 1 }])}>
            {t.incidents.addDeadline}
          </button>
        )}
      </fieldset>
      <Field label={t.incidents.notice}>
        <select name="notice" className="input" defaultValue={value?.notice ?? 0}>
          <option value={0}>{t.incidents.noticeAlways}</option>
          {leads.map((s) => <option key={s} value={s}>{t.incidents.noticeBefore.replace('{}', duration(s * 1000, t.incidents.units))}</option>)}
        </select>
      </Field>
      <ServicePicker {...picker} chosen={value?.services} maintenance />
    </>
  )
}

const windowOf = (data: FormData) => ({
  title: data.get('title'), description: data.get('description'), notice: Number(data.get('notice')), services: picked(data), start: fromLocalInput(String(data.get('start'))),
  deadlines: data.getAll('deadlineAt').map((at, i) => ({ at: fromLocalInput(String(at)), message: String(data.getAll('deadlineMessage')[i]) })),
})

export function IncidentsSection({ language, services, statuses }: { language: Language; services: Service[]; statuses: Status[] }) {
  const t = languages[language]
  const picker = { language, services, statuses }
  const [data, setData] = useState<AdminIncidents>()
  const [error, setError] = useState<string>()
  const load = useCallback(async () => {
    try {
      setData(await request<AdminIncidents>('GET', '/api/incidents'))
    } catch (err) {
      setError(t.errors[errorCode(err)])
    }
  }, [t])
  useEffect(() => void load(), [load])

  const send = async (method: string, path: string, body?: unknown) => {
    setError(undefined)
    await request(method, path, body)
    await load()
  }
  const remove = (path: string) => void send('DELETE', path).catch((err) => setError(t.errors[errorCode(err)]))
  const chosen = (affected: Affected[]) => services.filter((s) => affected.some((a) => a.id === s.id)).map((s) => ({ ...s, to: `/admin/services/${s.id}` }))
  const followers = (key: string) => data?.followers?.[key] ? <p className="text-sm text-slate-500">{t.follow.followers}: {data.followers[key]}</p> : null

  const incident = (i: AdminIncidents['incidents'][number]) => (
    <div key={i.id} className="flex flex-col gap-2">
      <IncidentCard language={language} incident={{ ...i, services: chosen(i.services), updates: i.updates.map((u) => ({ ...u, at: u.at * 1000 })) }}
        amend={(u) => (
          <FoldedForm key={u.text} t={t} title={t.incidents.amend} send={(f) => send('PUT', `/api/incidents/${i.id}/updates/${u.id}`, { text: f.get('text') })}>
            <Field label={t.incidents.text}><textarea name="text" className="input" rows={3} maxLength={2000} defaultValue={u.text} /></Field>
          </FoldedForm>
        )} />
      {followers(`incident-${i.id}`)}
      <div className="flex flex-wrap items-start gap-2">
        <FoldedForm t={t} title={t.incidents.update} send={(f) => send('POST', `/api/incidents/${i.id}/updates`, { stage: f.get('stage'), text: f.get('text') })}>
          <UpdateFields t={t} stage={i.updates[0].stage} />
        </FoldedForm>
        <FoldedForm key={JSON.stringify([i.title, i.services])} t={t} title={t.incidents.edit}
          send={(f) => send('PUT', `/api/incidents/${i.id}`, { title: f.get('title'), services: picked(f) })}>
          <TitleField t={t} value={i.title} />
          <ServicePicker {...picker} chosen={i.services} />
        </FoldedForm>
        <ConfirmButton t={t} label={t.remove} question={t.incidents.removeIncident} onYes={() => remove(`/api/incidents/${i.id}`)} />
      </div>
    </div>
  )

  const open = data?.incidents.filter((i) => i.updates[0].stage !== 'resolved') ?? []
  const done = data?.incidents.filter((i) => i.updates[0].stage === 'resolved') ?? []
  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-lg font-semibold">{t.incidents.title}</h2>
      {error && <p role="alert" className="text-red-700">{error}</p>}
      {open.map(incident)}
      <FoldedForm t={t} title={t.incidents.add}
        send={(f) => send('POST', '/api/incidents', { title: f.get('title'), services: picked(f), stage: f.get('stage'), text: f.get('text') })}>
        <TitleField t={t} />
        <ServicePicker {...picker} />
        <UpdateFields t={t} stage="investigating" />
      </FoldedForm>
      {done.length > 0 && (
        <details>
          <summary className="cursor-pointer text-sm text-slate-500">{t.incidents.past} ({done.length})</summary>
          <div className="mt-2 flex flex-col gap-3">{done.map(incident)}</div>
        </details>
      )}

      <h2 className="mt-3 text-lg font-semibold">{t.incidents.maintenance}</h2>
      {data?.maintenance.map((m) => (
        <div key={m.id} className="card flex flex-col gap-2 px-4 py-3">
          <p className="text-sm text-slate-600">{when(m.start * 1000, language)} – {m.end ? when(m.end * 1000, language) : t.incidents.untilFinished}</p>
          {m.title && <h3 className="font-semibold break-words">{m.title}</h3>}
          <p className="text-sm break-words whitespace-pre-line">{m.description}</p>
          <ServiceChips services={chosen(m.services)} language={language} />
          {followers(`maintenance-${m.id}`)}
          <div className="flex flex-wrap items-start gap-2">
            <FoldedForm key={JSON.stringify(m)} t={t} title={t.incidents.edit} send={(f) => send('PUT', `/api/maintenance/${m.id}`, windowOf(f))}>
              <MaintenanceFields {...picker} value={m} />
            </FoldedForm>
            {m.start * 1000 <= Date.now() && (!m.end || m.end * 1000 > Date.now()) && (
              <ConfirmButton t={t} label={t.incidents.finish} question={t.incidents.finishQuestion}
                onYes={() => void send('POST', `/api/maintenance/${m.id}/finish`).catch((err) => setError(t.errors[errorCode(err)]))} />
            )}
            <ConfirmButton t={t} label={t.remove} question={t.incidents.removeMaintenance} onYes={() => remove(`/api/maintenance/${m.id}`)} />
          </div>
        </div>
      ))}
      {/* A new key empties the list of deadlines too, which a form reset cannot. */}
      <FoldedForm key={data?.maintenance.length} t={t} title={t.incidents.addMaintenance} send={(f) => send('POST', '/api/maintenance', windowOf(f))}>
        <MaintenanceFields {...picker} />
      </FoldedForm>
    </section>
  )
}
