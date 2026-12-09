import { IconBulb, IconCircleCheck, IconEye, IconFlag, IconPencil, IconSearch, IconTrash } from '@tabler/icons-react'
import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { errorCode, request, type AdminIncidents, type Affected, type Maintenance, type Service, type Stage, type Status, type Tag, type Template } from './api'
import { DateTimeField, NumberField, Segmented } from './Controls'
import { ConfirmButton } from './Groups'
import { languages, type Language, type Strings } from './i18n'
import { duration, fromLocalInput, named, spread, toggleTag } from './rules'
import { ServiceChips, ServiceName } from './ServiceArt'
import { statusName } from './StatusBadge'
import { choice, Window } from './Window'

type Incident = AdminIncidents['incidents'][number]
type Tab = 'incidents' | 'maintenance' | 'templates'
/** What the window over the page is for. */
type Open =
  | { kind: 'incident'; of?: Incident }
  | { kind: 'update'; of: Incident }
  | { kind: 'maintenance'; of?: Maintenance }
  | { kind: 'template'; of?: Template }

// How long before its start maintenance may be announced on the main page, in seconds.
const leads = [3600, 6 * 3600, 86400, 3 * 86400, 7 * 86400]
const stages: Stage[] = ['reported', 'investigating', 'identified', 'monitoring', 'resolved']
const stageIcons = { reported: IconFlag, investigating: IconSearch, identified: IconBulb, monitoring: IconEye, resolved: IconCircleCheck }
const iconButton = 'shrink-0 cursor-pointer rounded-full p-1.5 text-slate-500 transition hover:bg-slate-500/15 hover:text-accent-ink'
const when = (seconds: number, language: Language) => new Date(seconds * 1000).toLocaleString(language, { dateStyle: 'medium', timeStyle: 'short' })

function Field({ label, children }: { label: string; children: ReactNode }) {
  return <label className="flex flex-col gap-1">{label}{children}</label>
}

type PickerProps = { language: Language; services: Service[]; statuses: Status[]; tags: Tag[] }
/** What a template keeps of the picker. */
type Kept = Pick<Template, 'services' | 'tags' | 'overrides'>

// In a template a service brought by a tag may simply do as the tag does.
const asTag = -1

/**
 * Which services are affected and what each of them shows meanwhile. A tag picks
 * its services at once; a template (kept) remembers the tag itself instead.
 */
function ServicePicker({ language, services, statuses, tags, chosen = [], pressed, kept, template, maintenance }:
  PickerProps & { chosen?: Affected[]; pressed?: number[]; kept?: Kept; template?: boolean; maintenance?: boolean }) {
  const t = languages[language]
  const [on, setOn] = useState(() => new Set((kept?.services ?? chosen).map((c) => c.id)))
  const [down, setDown] = useState(() => new Set((kept?.tags?.map((x) => x.id) ?? pressed ?? []).filter((id) => tags.some((x) => x.id === id))))
  const usual = maintenance ? (statuses.find((s) => s.builtin === 'maintenance')?.id ?? 0) : 0
  const offered = statuses.filter((s) => s.builtin !== 'nodata' && (maintenance || s.builtin !== 'maintenance'))
  const brought = new Set(template ? tags.filter((x) => down.has(x.id)).flatMap((x) => x.services) : [])
  const shown = services.filter((s) => on.has(s.id) || brought.has(s.id))
  const toggle = (id: number, yes: boolean) => {
    const next = new Set(on)
    if (yes) next.add(id)
    else next.delete(id)
    setOn(next)
  }
  const press = (id: number) => {
    const next = toggleTag(on, down, id, tags)
    // A template keeps the tag, so its services are not picked one by one.
    if (!template) setOn(next.services)
    setDown(next.pressed)
  }
  const options = (
    <>
      {!maintenance && <option value={0}>{t.incidents.byChecks}</option>}
      {offered.map((x) => <option key={x.id} value={x.id}>{statusName(x, language)}</option>)}
    </>
  )
  const row = (key: string, label: string, name: string, value: number, inherit?: boolean) => (
    <div key={key} className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
      <span className="min-w-0 break-words">{label}</span>
      <select name={name} className="input w-auto" aria-label={`${label}: ${t.incidents.status}`} defaultValue={value}>
        {inherit && <option value={asTag}>{t.tags.asTag}</option>}
        {options}
      </select>
    </div>
  )
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="mb-1">{t.incidents.services}</legend>
      {tags.length > 0 && (
        <div role="group" aria-label={t.tabs.tags} className="flex flex-wrap gap-2">
          {tags.map((x) => (
            <button key={x.id} type="button" aria-pressed={down.has(x.id)} onClick={() => press(x.id)}
              className="cursor-pointer rounded-lg bg-slate-500/10 px-2.5 py-1 break-all aria-pressed:bg-accent aria-pressed:text-on-accent"># {x.name}</button>
          ))}
        </div>
      )}
      <div className="flex flex-wrap gap-2">
        {services.map((s) => (
          <label key={s.id} className={choice}>
            <input type="checkbox" name={brought.has(s.id) ? undefined : 'services'} value={s.id} className="sr-only" disabled={brought.has(s.id)}
              checked={on.has(s.id) || brought.has(s.id)} onChange={(e) => toggle(s.id, e.target.checked)} />
            <ServiceName service={s}>{named(s, language)}</ServiceName>
          </label>
        ))}
      </div>
      {template && tags.filter((x) => down.has(x.id)).map((x) => (
        <div key={x.id}>
          <input type="hidden" name="tags" value={x.id} />
          {row(`tag${x.id}`, `# ${x.name}`, `tag-${x.id}`, kept?.tags?.find((k) => k.id === x.id)?.status ?? usual)}
        </div>
      ))}
      {!template && shown.length > 1 && (
        <label className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 border-b border-slate-200 pb-2 text-slate-500">
          {t.tags.all}
          {/* It only sets the ones below, each of which can then be changed. */}
          <select className="input w-auto" value="" onChange={(e) => e.currentTarget.closest('fieldset')!
            .querySelectorAll<HTMLSelectElement>('select[name^="status-"]').forEach((x) => { x.value = e.currentTarget.value })}>
            <option value="" disabled>—</option>
            {options}
          </select>
        </label>
      )}
      {shown.map((s) => {
        const covered = brought.has(s.id)
        const own = covered ? kept?.overrides?.find((c) => c.id === s.id)?.status : (kept?.services ?? chosen).find((c) => c.id === s.id)?.status
        return row(`${s.id}-${covered}`, named(s, language), covered ? `over-${s.id}` : `status-${s.id}`, own ?? (covered ? asTag : usual), covered)
      })}
    </fieldset>
  )
}

const picked = (data: FormData): Affected[] => data.getAll('services').map((id) => ({ id: Number(id), status: Number(data.get(`status-${id}`)) }))

/** What a template stores: the tags, what was picked besides them, and the exceptions. */
const keptOf = (data: FormData): Kept => ({
  services: picked(data),
  tags: data.getAll('tags').map((id) => ({ id: Number(id), status: Number(data.get(`tag-${id}`)) })),
  overrides: [...data].filter(([name, value]) => name.startsWith('over-') && Number(value) !== asTag).map(([name, value]) => ({ id: Number(name.slice(5)), status: Number(value) })),
})

function UpdateFields({ t, stage, text }: { t: Strings; stage: Stage; text?: string }) {
  return (
    <>
      <fieldset>
        <legend className="mb-1">{t.incidents.stage}</legend>
        <div className="flex flex-wrap gap-2">
          {stages.map((s) => {
            const Icon = stageIcons[s]
            return (
              <label key={s} className={choice}>
                <input type="radio" name="stage" value={s} className="sr-only" defaultChecked={s === stage} />
                <Icon aria-hidden="true" className="size-4" />
                {t.incidents.stages[s]}
              </label>
            )
          })}
        </div>
      </fieldset>
      <Field label={t.incidents.text}><textarea name="text" className="input" rows={3} maxLength={2000} defaultValue={text} /></Field>
    </>
  )
}

function TitleField({ t, value }: { t: Strings; value?: string }) {
  return <Field label={t.incidents.name}><input name="title" className="input" maxLength={80} defaultValue={value} /></Field>
}

function DescriptionField({ t, value }: { t: Strings; value?: string }) {
  return <Field label={t.incidents.description}><textarea name="description" className="input" rows={3} maxLength={2000} defaultValue={value} /></Field>
}

function NoticeField({ t, value }: { t: Strings; value?: number }) {
  return (
    <Field label={t.incidents.notice}>
      <select name="notice" className="input" defaultValue={value ?? 0}>
        <option value={0}>{t.incidents.noticeAlways}</option>
        {leads.map((s) => <option key={s} value={s}>{t.incidents.noticeBefore.replace('{}', duration(s * 1000, t.incidents.units))}</option>)}
      </select>
    </Field>
  )
}

/** The coming full hour, in seconds. */
const nextHour = () => Math.ceil(Date.now() / 3600_000) * 3600

type Planned = Pick<Maintenance, 'title' | 'description' | 'notice' | 'services' | 'start' | 'deadlines'>

function MaintenanceFields({ value, pressed, ...picker }: PickerProps & { value?: Planned; pressed?: number[] }) {
  const t = languages[picker.language]
  const calendar = { language: picker.language, done: t.files.done, clear: t.files.clear }
  // A new window starts on the coming hour and lasts one.
  const [next] = useState(nextHour)
  const [rows, setRows] = useState(() => (value ? value.deadlines : [{ at: next + 3600, message: '' }]).map((d, key) => ({ ...d, key })))
  return (
    <>
      <TitleField t={t} value={value?.title} />
      <DescriptionField t={t} value={value?.description} />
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
      <NoticeField t={t} value={value?.notice} />
      <ServicePicker {...picker} chosen={value?.services} pressed={pressed} maintenance />
    </>
  )
}

const windowOf = (data: FormData) => ({
  title: data.get('title'), description: data.get('description'), notice: Number(data.get('notice')), services: picked(data), start: fromLocalInput(String(data.get('start'))),
  deadlines: data.getAll('deadlineAt').map((at, i) => ({ at: fromLocalInput(String(at)), message: String(data.getAll('deadlineMessage')[i]) })),
})

/** The templates of one kind, to fill a new form from. */
function FromTemplate({ t, templates, value, onChange }: { t: Strings; templates: Template[]; value?: number; onChange: (template?: Template) => void }) {
  if (templates.length === 0) return null
  return (
    <Field label={t.incidents.fromTemplate}>
      <select className="input" value={value ?? 0} onChange={(e) => onChange(templates.find((x) => x.id === Number(e.target.value)))}>
        <option value={0}>{t.incidents.noTemplate}</option>
        {templates.map((x) => <option key={x.id} value={x.id}>{x.title}</option>)}
      </select>
    </Field>
  )
}

type Send = (method: string, path: string, body?: unknown) => Promise<void>
type Forms = PickerProps & { send: Send; onClose: () => void; templates: Template[] }

function IncidentWindow({ of, templates, send, onClose, ...picker }: Forms & { of?: Incident }) {
  const t = languages[picker.language]
  const [from, setFrom] = useState<Template>()
  return (
    <Window t={t} title={of ? t.incidents.edit : t.incidents.add} onClose={onClose}
      send={(f) => of
        ? send('PUT', `/api/incidents/${of.id}`, { title: f.get('title'), services: picked(f) })
        : send('POST', '/api/incidents', { title: f.get('title'), services: picked(f), stage: f.get('stage'), text: f.get('text') })}>
      {!of && <FromTemplate t={t} templates={templates.filter((x) => x.kind === 'incident')} value={from?.id} onChange={setFrom} />}
      {/* A new key fills the fields anew. */}
      <div key={from?.id ?? 0} className="flex flex-col gap-3">
        <TitleField t={t} value={of?.title ?? from?.title} />
        <ServicePicker {...picker} chosen={of?.services ?? (from && spread(from, picker.tags))} pressed={from?.tags?.map((x) => x.id)} />
        {!of && <UpdateFields t={t} stage={from?.stage ?? 'reported'} text={from?.text} />}
      </div>
    </Window>
  )
}

function MaintenanceWindow({ of, templates, send, onClose, ...picker }: Forms & { of?: Maintenance }) {
  const t = languages[picker.language]
  const [from, setFrom] = useState<Template>()
  const start = nextHour()
  const filled = from && {
    title: from.title, description: from.description ?? '', notice: from.notice ?? 0, services: spread(from, picker.tags), start,
    deadlines: from.duration ? [{ at: start + from.duration, message: '' }] : [],
  }
  return (
    <Window t={t} title={of ? t.incidents.edit : t.incidents.addMaintenance} onClose={onClose}
      send={(f) => of ? send('PUT', `/api/maintenance/${of.id}`, windowOf(f)) : send('POST', '/api/maintenance', windowOf(f))}>
      {!of && <FromTemplate t={t} templates={templates.filter((x) => x.kind === 'maintenance')} value={from?.id} onChange={setFrom} />}
      <div key={from?.id ?? 0} className="flex flex-col gap-3">
        <MaintenanceFields {...picker} value={of ?? filled} pressed={from?.tags?.map((x) => x.id)} />
      </div>
    </Window>
  )
}

function TemplateWindow({ of, send, onClose, ...picker }: Forms & { of?: Template }) {
  const t = languages[picker.language]
  const [kind, setKind] = useState<Template['kind']>(of?.kind ?? 'incident')
  return (
    <Window t={t} title={of ? t.incidents.edit : t.incidents.addTemplate} onClose={onClose}
      send={(f) => {
        const body = { kind, title: f.get('title'), ...keptOf(f), ...(kind === 'incident'
          ? { stage: f.get('stage'), text: f.get('text') }
          : { description: f.get('description'), duration: Math.round(Number(f.get('duration'))) * 60, notice: Number(f.get('notice')) }) }
        return of ? send('PUT', `/api/templates/${of.id}`, body) : send('POST', '/api/templates', body)
      }}>
      {!of && <Segmented label={t.incidents.templates} value={kind} onChange={setKind}
        options={[['incident', t.incidents.kinds.incident], ['maintenance', t.incidents.kinds.maintenance]]} />}
      <div key={kind} className="flex flex-col gap-3">
        <TitleField t={t} value={of?.title} />
        {kind === 'maintenance' && (
          <>
            <DescriptionField t={t} value={of?.description} />
            <Field label={t.incidents.duration}><NumberField name="duration" className="input" min={0} defaultValue={of ? (of.duration ?? 0) / 60 : 60} /></Field>
            <NoticeField t={t} value={of?.notice} />
          </>
        )}
        <ServicePicker {...picker} kept={of} template maintenance={kind === 'maintenance'} />
        {kind === 'incident' && <UpdateFields t={t} stage={of?.stage ?? 'reported'} text={of?.text} />}
      </div>
    </Window>
  )
}

/** An update's words with a pencil after them that turns them into a field. */
function UpdateText({ t, text, className, save }: { t: Strings; text: string; className: string; save: (text: string) => Promise<unknown> }) {
  const [editing, setEditing] = useState(false)
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)
  if (!editing) {
    return (
      <p className={className}>
        {text}
        <button type="button" className="ml-1.5 inline cursor-pointer align-[-0.15em] text-slate-500 hover:text-accent-ink"
          aria-label={t.incidents.amend} title={t.incidents.amend} onClick={() => { setError(undefined); setEditing(true) }}>
          <IconPencil aria-hidden="true" className="inline size-[1em]" />
        </button>
      </p>
    )
  }
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setBusy(true)
    try {
      await save(String(new FormData(e.currentTarget).get('text')))
      setEditing(false)
    } catch (err) {
      setError(t.errors[errorCode(err)])
    }
    setBusy(false)
  }
  return (
    <form onSubmit={submit} noValidate className="mt-2 flex flex-col gap-2 text-sm">
      <textarea name="text" className="input" rows={3} maxLength={2000} autoFocus aria-label={t.incidents.text} defaultValue={text} />
      {error && <p role="alert" className="text-red-700">{error}</p>}
      <div className="flex gap-2">
        <button className="button" disabled={busy}>{t.save}</button>
        <button type="button" className="button-quiet" onClick={() => setEditing(false)}>{t.cancel}</button>
      </div>
    </form>
  )
}

/** The head of a card: its name, what the clock says, and what can be done with it. */
function Head({ t, title, badge, tone, onEdit, question, onRemove }:
  { t: Strings; title: string; badge?: string; tone?: string; onEdit: () => void; question: string; onRemove: () => void }) {
  return (
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
      <h3 className="min-w-0 flex-1 text-base font-semibold break-words">{title}</h3>
      {badge && <span className={`rounded-full px-2.5 py-0.5 text-xs font-medium tabular-nums ${tone}`}>{badge}</span>}
      <button type="button" className={iconButton} aria-label={t.incidents.edit} title={t.incidents.edit} onClick={onEdit}>
        <IconPencil aria-hidden="true" className="size-4.5" />
      </button>
      <ConfirmButton t={t} label={t.remove} question={question} onYes={onRemove} icon={<IconTrash aria-hidden="true" className="size-4.5" />} />
    </div>
  )
}

/** What has ended, one line until opened. */
function Ended({ title, note, children }: { title: string; note: string; children: ReactNode }) {
  return (
    <details>
      <summary className="card flex cursor-pointer flex-wrap items-center justify-between gap-x-3 px-4 py-2.5">
        <span className="min-w-0 break-words">{title}</span>
        <span className="flex items-center gap-1.5 text-sm text-slate-500"><IconCircleCheck aria-hidden="true" className="size-4 text-green-700" />{note}</span>
      </summary>
      <div className="mt-2">{children}</div>
    </details>
  )
}

export function IncidentsSection({ language, services, statuses, tags }: PickerProps) {
  const t = languages[language]
  const [data, setData] = useState<AdminIncidents>()
  const [error, setError] = useState<string>()
  const [tab, setTab] = useState<Tab>('incidents')
  const [open, setOpen] = useState<Open>()
  const [now, setNow] = useState(() => Date.now() / 1000)
  const load = useCallback(async () => {
    try {
      setData(await request<AdminIncidents>('GET', '/api/incidents'))
    } catch (err) {
      setError(t.errors[errorCode(err)])
    }
  }, [t])
  useEffect(() => void load(), [load])
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now() / 1000), 15000)
    return () => clearInterval(timer)
  }, [])

  const send: Send = async (method, path, body) => {
    setError(undefined)
    await request(method, path, body)
    await load()
  }
  const act = (method: string, path: string) => void send(method, path).catch((err) => setError(t.errors[errorCode(err)]))
  const chips = (affected: Affected[]) => (
    <ServiceChips language={language} services={services.filter((s) => affected.some((a) => a.id === s.id)).map((s) => ({ ...s, to: `/admin/services/${s.id}` }))} />
  )
  const followers = (key: string) => data?.followers?.[key] ? <p className="text-slate-500">{t.follow.followers}: {data.followers[key]}</p> : null
  const lasted = (seconds: number) => duration(seconds * 1000, t.incidents.units)

  const resolved = (i: Incident) => i.updates[0].stage === 'resolved'
  const began = (i: Incident) => i.updates[i.updates.length - 1].at
  const incident = (i: Incident) => {
    const ended = resolved(i)
    return (
      <article key={i.id} className={`card flex flex-col gap-3 px-4 py-3 text-sm ${ended ? '' : 'ring-orange-400'}`}>
        <Head t={t} title={i.title} badge={`${ended ? t.incidents.lasted : t.incidents.lasting} ${lasted((ended ? i.updates[0].at : now) - began(i))}`}
          tone={ended ? 'bg-green-600/15 text-green-700' : 'bg-orange-500/15 text-orange-700'}
          onEdit={() => setOpen({ kind: 'incident', of: i })} question={t.incidents.removeIncident} onRemove={() => act('DELETE', `/api/incidents/${i.id}`)} />
        {chips(i.services)}
        <ol className="ml-2.5 flex flex-col gap-3 border-l-2 border-slate-200 pl-5">
          {i.updates.map((u, n) => {
            const Icon = stageIcons[u.stage]
            return (
              <li key={u.id} className="relative break-words">
                <span className={`absolute top-0 -left-8 grid size-[1.4rem] place-items-center rounded-full bg-card ${n ? 'text-slate-500' : ended ? 'text-green-700' : 'text-orange-700'}`}>
                  <Icon aria-hidden="true" className="size-4" />
                </span>
                <div className="flex flex-wrap items-baseline justify-between gap-x-3">
                  <span className={n ? '' : 'font-semibold'}>{t.incidents.stages[u.stage]}</span>
                  <time className="text-xs text-slate-500 tabular-nums" dateTime={new Date(u.at * 1000).toISOString()}>{when(u.at, language)}</time>
                </div>
                <UpdateText t={t} text={u.text} className={`whitespace-pre-line ${n ? 'text-slate-600' : ''}`}
                  save={(text) => send('PUT', `/api/incidents/${i.id}/updates/${u.id}`, { text })} />
              </li>
            )
          })}
        </ol>
        {followers(`incident-${i.id}`)}
        <button type="button" className="button-quiet self-start" onClick={() => setOpen({ kind: 'update', of: i })}>{t.incidents.update}</button>
      </article>
    )
  }

  const over = (m: Maintenance) => m.end > 0 && m.end <= now
  const maintenance = (m: Maintenance) => {
    const ongoing = m.start <= now && !over(m)
    const badge = over(m) ? undefined
      : !ongoing ? `${t.incidents.startsIn} ${lasted(m.start - now)}`
        : m.end ? `${t.incidents.left} ${lasted(m.end - now)}` : t.incidents.ongoing
    return (
      <article key={m.id} className="card flex flex-col gap-3 px-4 py-3 text-sm">
        <Head t={t} title={m.title || t.incidents.maintenance} badge={badge} tone="bg-accent/15 text-accent-ink"
          onEdit={() => setOpen({ kind: 'maintenance', of: m })} question={t.incidents.removeMaintenance} onRemove={() => act('DELETE', `/api/maintenance/${m.id}`)} />
        <p className="-mt-2 text-xs text-slate-500 tabular-nums">{when(m.start, language)} – {m.end ? when(m.end, language) : t.incidents.untilFinished}</p>
        <p className="break-words whitespace-pre-line">{m.description}</p>
        {chips(m.services)}
        {followers(`maintenance-${m.id}`)}
        {ongoing && <div className="flex"><ConfirmButton t={t} label={t.incidents.finish} question={t.incidents.finishQuestion} onYes={() => act('POST', `/api/maintenance/${m.id}/finish`)} /></div>}
      </article>
    )
  }

  const past = data?.incidents.filter(resolved) ?? []
  const done = data?.maintenance.filter(over) ?? []
  const add = {
    incidents: [t.incidents.add, { kind: 'incident' }],
    maintenance: [t.incidents.addMaintenance, { kind: 'maintenance' }],
    templates: [t.incidents.addTemplate, { kind: 'template' }],
  } as const
  const forms = { language, services, statuses, tags, send, onClose: () => setOpen(undefined), templates: data?.templates ?? [] }
  return (
    <section className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <Segmented label={t.incidents.title} value={tab} onChange={setTab}
          options={[['incidents', t.incidents.title], ['maintenance', t.incidents.maintenance], ['templates', t.incidents.templates]]} />
        <button type="button" className="button" onClick={() => setOpen(add[tab][1])}>{add[tab][0]}</button>
      </div>
      {error && <p role="alert" className="text-red-700">{error}</p>}
      {data && tab === 'incidents' && (
        <>
          {data.incidents.length === 0 && <p className="text-slate-500">{t.incidents.none}</p>}
          {data.incidents.filter((i) => !resolved(i)).map(incident)}
          {past.length > 0 && <h3 className="mt-2 text-sm text-slate-500">{t.incidents.past}</h3>}
          {past.map((i) => <Ended key={i.id} title={i.title} note={`${when(began(i), language)} · ${lasted(i.updates[0].at - began(i))}`}>{incident(i)}</Ended>)}
        </>
      )}
      {data && tab === 'maintenance' && (
        <>
          {data.maintenance.length === 0 && <p className="text-slate-500">{t.incidents.noMaintenance}</p>}
          {data.maintenance.filter((m) => !over(m)).map(maintenance)}
          {done.length > 0 && <h3 className="mt-2 text-sm text-slate-500">{t.incidents.pastMaintenance}</h3>}
          {done.map((m) => <Ended key={m.id} title={m.title || t.incidents.maintenance} note={when(m.end, language)}>{maintenance(m)}</Ended>)}
        </>
      )}
      {data && tab === 'templates' && (
        <>
          {data.templates.length === 0 && <p className="text-slate-500">{t.incidents.noTemplates}</p>}
          {data.templates.map((x) => (
            <div key={x.id} className="card px-4 py-2 text-sm">
              <Head t={t} title={x.title} badge={t.incidents.kinds[x.kind]} tone={x.kind === 'incident' ? 'bg-orange-500/15 text-orange-700' : 'bg-accent/15 text-accent-ink'}
                onEdit={() => setOpen({ kind: 'template', of: x })} question={t.incidents.removeTemplate} onRemove={() => act('DELETE', `/api/templates/${x.id}`)} />
            </div>
          ))}
        </>
      )}

      {open?.kind === 'incident' && <IncidentWindow {...forms} of={open.of} />}
      {open?.kind === 'update' && (
        <Window t={t} title={t.incidents.update} onClose={forms.onClose}
          send={(f) => send('POST', `/api/incidents/${open.of.id}/updates`, { stage: f.get('stage'), text: f.get('text') })}>
          <UpdateFields t={t} stage={open.of.updates[0].stage} />
        </Window>
      )}
      {open?.kind === 'maintenance' && <MaintenanceWindow {...forms} of={open.of} />}
      {open?.kind === 'template' && <TemplateWindow {...forms} of={open.of} />}
    </section>
  )
}
