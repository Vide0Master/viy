import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { ApiError, errorCode, request, type AdminIncidents, type Affected, type Maintenance, type PublicIncident, type PublicMaintenance, type Service, type Stage, type Status } from './api'
import { DateTimeField } from './Controls'
import { ConfirmButton } from './Groups'
import { languages, type Language, type Strings } from './i18n'
import { fromLocalInput, named } from './rules'
import { statusName } from './StatusBadge'

const stages: Stage[] = ['investigating', 'identified', 'monitoring', 'resolved']
const when = (ms: number, language: Language) => new Date(ms).toLocaleString(language, { dateStyle: 'medium', timeStyle: 'short' })

export function IncidentCard({ incident, language }: { incident: PublicIncident; language: Language }) {
  const t = languages[language]
  const open = incident.updates[0].stage !== 'resolved'
  return (
    <article className={`flex flex-col gap-2 rounded-xl border px-4 py-3 ${open ? 'border-orange-300 bg-orange-50' : 'border-transparent bg-card shadow-sm'}`}>
      <h3 className="font-semibold break-words">{incident.title}</h3>
      {incident.services.length > 0 && <p className="text-sm break-words text-slate-600">{incident.services.map((s) => named(s, language)).join(', ')}</p>}
      <ul className="flex flex-col gap-1 text-sm">
        {incident.updates.map((u, i) => (
          <li key={i} className="break-words whitespace-pre-line">
            <span className="font-medium">{t.incidents.stages[u.stage]}</span>
            <span className="text-slate-500"> · {when(u.at, language)}</span>
            {u.text && <div>{u.text}</div>}
          </li>
        ))}
      </ul>
    </article>
  )
}

/** What is wrong or announced right now. */
export function Notices({ language, incidents, maintenance }: { language: Language; incidents: PublicIncident[]; maintenance: PublicMaintenance[] }) {
  const t = languages[language]
  return (
    <>
      {incidents.map((i) => <IncidentCard key={i.id} incident={i} language={language} />)}
      {maintenance.map((m) => (
        <article key={m.id} className="flex flex-col gap-1 rounded-xl border border-blue-300 bg-blue-50 px-4 py-3">
          <h3 className="font-semibold">{m.start <= Date.now() ? t.incidents.ongoing : t.incidents.planned}</h3>
          <p className="text-sm text-slate-600">
            {when(m.start, language)} – {m.end ? when(m.end, language) : t.incidents.untilFinished}
            {m.extended && <span className="font-medium text-orange-700"> · {t.incidents.extended}</span>}
          </p>
          {m.services.length > 0 && <p className="text-sm break-words text-slate-600">{m.services.map((s) => named(s, language)).join(', ')}</p>}
          <p className="text-sm break-words whitespace-pre-line">{m.description}</p>
          {m.message && <p className="text-sm font-medium break-words whitespace-pre-line">{m.message}</p>}
        </article>
      ))}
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
      <ServicePicker {...picker} chosen={value?.services} maintenance />
    </>
  )
}

const windowOf = (data: FormData) => ({
  description: data.get('description'), services: picked(data), start: fromLocalInput(String(data.get('start'))),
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
  const chosen = (affected: Affected[]) => services.filter((s) => affected.some((a) => a.id === s.id))
  const names = (affected: Affected[]) => chosen(affected).map((s) => named(s, language)).join(', ')

  const incident = (i: AdminIncidents['incidents'][number]) => (
    <div key={i.id} className="flex flex-col gap-2">
      <IncidentCard language={language} incident={{ ...i, services: chosen(i.services), updates: i.updates.map((u) => ({ ...u, at: u.at * 1000 })) }} />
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
          <p className="text-sm text-slate-600">{when(m.start * 1000, language)} – {m.end ? when(m.end * 1000, language) : t.incidents.untilFinished} · {names(m.services)}</p>
          <p className="text-sm break-words whitespace-pre-line">{m.description}</p>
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
