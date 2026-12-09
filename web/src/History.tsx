import { IconArrowLeft, IconHome } from '@tabler/icons-react'
import { NumberField } from './Controls'
import { useEffect, useState, type FormEvent } from 'react'
import { Link, useParams } from 'react-router'
import { errorCode, request, type ErrorCode, type HistorySettings, type PastEvents, type PublicService, type ServiceHistory, type StatusLook } from './api'
import { Chart, SpanPicker, type Span } from './Chart'
import { DayBars } from './DayBars'
import { IncidentCard, Notices } from './Incidents'
import { languages, type Language } from './i18n'
import { ServiceGlow, ServiceName, type Pictured } from './ServiceArt'
import { duration, groupByDay, type Point, named } from './rules'
import { maintenanceLook, StatusBadge } from './StatusBadge'
import { tag } from './clock'

/** Asks again every few seconds: often for the freshest range, rarely for long ones. */
export function usePolled<T>(path: string, seconds: number, onLost?: () => void) {
  const [data, setData] = useState<T>()
  const [error, setError] = useState<ErrorCode>()
  useEffect(() => {
    let timer: number | undefined
    let gone = false
    setData(undefined)
    setError(undefined)
    const poll = async () => {
      try {
        const next = await request<T>('GET', path)
        if (gone) return
        setData(next)
        setError(undefined)
      } catch (err) {
        if (gone) return
        if (errorCode(err) === 'unauthorized') onLost?.()
        setError(errorCode(err))
      }
      timer = window.setTimeout(poll, seconds * 1000)
    }
    void poll()
    return () => {
      gone = true
      clearTimeout(timer)
    }
  }, [path, seconds, onLost])
  return { data, error }
}

const every = (span: Span) => (span === '5m' ? 2 : span === '1h' ? 15 : 60)

/** What visitors see of one service. */
export function ServicePage({ language }: { language: Language }) {
  const t = languages[language]
  const { id } = useParams()
  const [span, setSpan] = useState<Span>('24h')
  const { data, error } = usePolled<PublicService>(`/api/public/services/${encodeURIComponent(id!)}?range=${span}`, every(span))
  const look = (status: number) => (status === maintenanceLook.id ? maintenanceLook : data?.statuses.find((s) => s.id === status || (status === 0 && s.builtin === 'nodata')))
  const service = data && { ...data, id: Number(id) }
  return (
    <div className="flex flex-col gap-4">
      <Link className="button-quiet inline-flex items-center gap-1.5 self-start" to="/"><IconHome aria-hidden="true" className="size-4" />{t.publicPage}</Link>
      {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}
      {!data && !error && <p data-loading>{t.loading}</p>}
      {data && service && (
        <>
          {/* The same plate as on the main page, so the page begins with what was clicked. */}
          <div data-plate={id} className="card arted relative flex flex-wrap items-center gap-3 px-4 py-4">
            <ServiceGlow service={service} />
            <h1 className="min-w-0 flex-1 text-xl font-semibold break-words"><ServiceName service={service}>{named(data, language)}</ServiceName></h1>
            <StatusBadge status={look(data.status)} language={language} />
            <div className="basis-full"><DayBars language={language} statuses={data.statuses} days={data.days} uptime={data.uptime} /></div>
          </div>
          <Notices language={language} incidents={data.incidents} maintenance={data.notices} follow={{ mail: data.subscriptions, push: data.push }} />
          <div className="card p-4">
            <Chart t={t} locale={language} points={data.points} span={span} unit={t.ms} label={t.history.responseTime}
              head={<SpanPicker t={t} value={span} onChange={setSpan} />} />
          </div>
          <Changes language={language} events={data.events} look={look} />
        </>
      )}
    </div>
  )
}

const firstChanges = 10

/** The statuses a service went through, newest first, day by day, with how long each held. */
function Changes({ language, events, look }: { language: Language; events: PublicService['events']; look: (status: number) => StatusLook | undefined }) {
  const t = languages[language]
  const [all, setAll] = useState(false)
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 15000)
    return () => clearInterval(timer)
  }, [])
  const newest = [...events].sort((a, b) => b.at - a.at)
  // Each held until the next one came; the newest holds still.
  const rows = newest.map((e, i) => ({ ...e, lasted: (i ? newest[i - 1].at : now) - e.at, current: i === 0 }))
  return (
    <section className="card flex flex-col gap-3 p-4">
      <h2 className="text-sm font-medium">{t.history.changes}</h2>
      {rows.length === 0 && <p className="text-sm text-slate-500">{t.history.noChanges}</p>}
      {groupByDay(all ? rows : rows.slice(0, firstChanges)).map((day) => (
        <div key={day[0].at}>
          <h3 className="text-xs text-slate-500">{new Date(day[0].at).toLocaleDateString(tag(language), { dateStyle: 'long' })}</h3>
          <ul className="divide-y divide-slate-500/15">
            {day.map((e) => (
              <li key={`${e.at}-${e.status}`} className="flex flex-wrap items-center gap-x-3 gap-y-1 py-2 text-sm">
                <StatusBadge status={look(e.status)} language={language} />
                <time className="text-slate-500 tabular-nums" dateTime={new Date(e.at).toISOString()}>{new Date(e.at).toLocaleTimeString(tag(language), { timeStyle: 'short' })}</time>
                <span className="ml-auto text-xs text-slate-500 tabular-nums">{e.current ? t.incidents.lasting : t.incidents.lasted} {duration(e.lasted, t.incidents.units)}</span>
              </li>
            ))}
          </ul>
        </div>
      ))}
      {!all && rows.length > firstChanges && <button type="button" className="button-quiet self-start" onClick={() => setAll(true)}>{t.history.showMore}</button>}
    </section>
  )
}

/** What happened lately, day by day. */
export function EventsPage({ language }: { language: Language }) {
  const t = languages[language]
  const { data, error } = usePolled<PastEvents>('/api/public/events', 60)
  const look = (status: number) => (status === maintenanceLook.id ? maintenanceLook : data?.statuses.find((s) => s.id === status || (status === 0 && s.builtin === 'nodata')))
  return (
    <div className="flex flex-col gap-5">
      <Link className="button-quiet inline-flex items-center gap-1.5 self-start" to="/"><IconHome aria-hidden="true" className="size-4" />{t.publicPage}</Link>
      <h1 className="text-xl font-semibold">{t.history.past}</h1>
      {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}
      {!data && !error && <p>{t.loading}</p>}
      {data && data.incidents.length > 0 && (
        <section className="flex flex-col gap-3">
          <h2 className="font-semibold">{t.incidents.past}</h2>
          {data.incidents.map((i) => <IncidentCard key={i.id} incident={i} language={language} />)}
        </section>
      )}
      {data?.events.length === 0 && <p className="text-slate-500">{t.history.noChanges}</p>}
      {data && groupByDay(data.events).map((day) => (
        <section key={day[0].at} className="flex flex-col gap-1">
          <h2 className="font-semibold">{new Date(day[0].at).toLocaleDateString(tag(language), { dateStyle: 'long' })}</h2>
          <ul className="card divide-y divide-slate-200">
            {day.map((e) => (
              <li key={`${e.service}-${e.at}-${e.status}`} className="flex flex-wrap items-center gap-3 px-4 py-2 text-sm">
                <span className="text-slate-500">{new Date(e.at).toLocaleTimeString(tag(language), { timeStyle: 'short' })}</span>
                <Link className="min-w-0 flex-1 font-medium break-words hover:underline" to={`/services/${e.service}`}>{named(e, language)}</Link>
                <StatusBadge status={look(e.status)} language={language} />
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  )
}

/** Every check of a service, for the administrator. */
export function ServiceHistoryPage({ id, service, status, language, onSessionLost }:
  { id: string; service?: Pictured; status?: StatusLook; language: Language; onSessionLost: () => void }) {
  const t = languages[language]
  const [span, setSpan] = useState<Span>('24h')
  const { data, error } = usePolled<ServiceHistory>(`/api/services/${encodeURIComponent(id)}/history?range=${span}`, every(span), onSessionLost)
  return (
    <div className="flex flex-col gap-4">
      <Link className="button-quiet inline-flex items-center gap-1.5 self-start" to="/admin/services"><IconArrowLeft aria-hidden="true" className="size-4" />{t.history.back}</Link>
      {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}
      {!data && !error && <p data-loading>{t.loading}</p>}
      {data && (
        <div className="card arted relative flex flex-wrap items-center gap-3 px-4 py-4">
          {service && <ServiceGlow service={service} />}
          <h1 className="min-w-0 flex-1 text-xl font-semibold break-words"><ServiceName service={service ?? { id: Number(id) }}>{named(data, language)}</ServiceName></h1>
          <StatusBadge status={status} language={language} />
          <div className="basis-full"><DayBars language={language} statuses={data.statuses} days={data.days} uptime={data.uptime} /></div>
        </div>
      )}
      {/* One period for all the graphs below. */}
      <div className="self-start"><SpanPicker t={t} value={span} onChange={setSpan} /></div>
      {data?.checks.map((c) => (
        <div key={c.id} className="card p-4">
          <Chart t={t} locale={language} points={c.points} span={span} unit={t.ms} label={`${c.type.toUpperCase()} ${c.target} · ${c.agent || t.noAgent}`} />
        </div>
      ))}
    </div>
  )
}

const hostMetrics = ['host.cpu.percent', 'host.mem.percent', 'host.disk.percent'] as const

function Metric({ language, agent, metric, span, onSessionLost }: { language: Language; agent: string; metric: (typeof hostMetrics)[number]; span: Span; onSessionLost: () => void }) {
  const t = languages[language]
  const { data, error } = usePolled<Point[]>(`/api/agents/${encodeURIComponent(agent)}/history?metric=${metric}&range=${span}`, every(span), onSessionLost)
  if (error) return <p role="alert" className="text-red-700">{t.errors[error]}</p>
  if (!data) return <p>{t.loading}</p>
  return <div className="card p-4"><Chart t={t} locale={language} points={data} span={span} unit="%" top={100} label={t.history.metrics[metric]} /></div>
}

export function AgentPage({ name, language, onSessionLost }: { name: string; language: Language; onSessionLost: () => void }) {
  const t = languages[language]
  const [span, setSpan] = useState<Span>('1h')
  return (
    <div className="flex flex-col gap-5">
      <Link className="button-quiet inline-flex items-center gap-1.5 self-start" to="/admin/agents"><IconArrowLeft aria-hidden="true" className="size-4" />{t.history.back}</Link>
      <h1 className="card px-4 py-4 text-xl font-semibold break-all">{name}</h1>
      <div className="self-start"><SpanPicker t={t} value={span} onChange={setSpan} /></div>
      {hostMetrics.map((m) => <Metric key={m} language={language} agent={name} metric={m} span={span} onSessionLost={onSessionLost} />)}
    </div>
  )
}

export function HistorySection({ language }: { language: Language }) {
  const t = languages[language]
  const [settings, setSettings] = useState<HistorySettings>()
  const [saved, setSaved] = useState(false)
  const [error, setError] = useState<ErrorCode>()
  useEffect(() => {
    request<HistorySettings>('GET', '/api/history/settings').then(setSettings).catch((err) => setError(errorCode(err)))
  }, [])
  function change(next: Partial<HistorySettings>) {
    setSaved(false)
    setSettings((s) => ({ ...s!, ...next }))
  }
  async function save(e: FormEvent) {
    e.preventDefault()
    setError(undefined)
    try {
      await request('PUT', '/api/history/settings', settings)
      setSaved(true)
    } catch (err) {
      setError(errorCode(err))
    }
  }
  return (
    <section className="flex flex-col gap-3">
      <h3 className="text-base font-semibold">{t.history.title}</h3>
      {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}
      {settings && (
        <form onSubmit={save} noValidate className="flex flex-wrap items-end gap-3">
          <label className="flex flex-col gap-1 text-sm">
            {t.history.keep}
            <NumberField min={1} max={3650} value={settings.days || ''} onChange={(e) => change({ days: Number(e.target.value) })} />
          </label>
          <label className="flex flex-col gap-1 text-sm">
            {t.history.bars}
            <select className="input" value={settings.pageDays} onChange={(e) => change({ pageDays: Number(e.target.value) })}>
              {[30, 60, 90].map((n) => <option key={n} value={n}>{n}</option>)}
            </select>
          </label>
          <button className="button">{saved ? t.history.saved : t.save}</button>
        </form>
      )}
    </section>
  )
}
