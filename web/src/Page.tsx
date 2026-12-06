import { useCallback, useEffect, useState } from 'react'
import { Link, Navigate, NavLink, useParams } from 'react-router'
import { Agents } from './Agents'
import { BackupSection } from './Backup'
import { errorCode, request, type Agent, type Banner, type Config, type ErrorCode, type LiveState, type PublicHistory, type PublicPage, type Service } from './api'
import { DayBars } from './Chart'
import { Arrows, Groups, swapped, type Act } from './Groups'
import { AgentPage, HistorySection, ServiceHistoryPage, usePolled } from './History'
import { IncidentsSection, Notices } from './Incidents'
import { MailSection } from './Mail'
import { languages, type Language } from './i18n'
import { Notifications } from './Notifications'
import { newCheck, ServicePanel } from './ServicePanel'
import { maintenanceLook, StatusBadge } from './StatusBadge'
import { Statuses } from './Statuses'
import { VersionSection } from './Updates'
import { adminPlace, adminTabs } from './rules'

const bannerColor: Record<Banner, string> = {
  ok: 'bg-green-700', degraded: 'bg-amber-700', partial: 'bg-orange-700', major: 'bg-red-700', nodata: 'bg-slate-600', maintenance: 'bg-blue-700',
}

function BannerBar({ banner, language }: { banner: Banner; language: Language }) {
  return <div className={`rounded-md px-5 py-3.5 text-lg font-semibold text-white ${bannerColor[banner]}`}>{languages[language].banners[banner]}</div>
}

const list = 'divide-y divide-slate-200 rounded-md border border-slate-200'
const row = 'flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3'

/** What anybody sees. */
export function PublicView({ language }: { language: Language }) {
  const t = languages[language]
  const [page, setPage] = useState<PublicPage>()
  const [failed, setFailed] = useState(false)
  const past = usePolled<PublicHistory>('/api/public/history', 60).data

  useEffect(() => {
    let timer: number | undefined
    let gone = false
    const poll = async () => {
      try {
        const next = await request<PublicPage>('GET', '/api/public')
        if (gone) return
        setPage(next)
        setFailed(false)
      } catch {
        if (gone) return
        setFailed(true)
      }
      timer = window.setTimeout(poll, 10000)
    }
    void poll()
    return () => {
      gone = true
      clearTimeout(timer)
    }
  }, [])

  if (!page) return <p role={failed ? 'alert' : undefined}>{failed ? t.errors.network : t.loading}</p>
  return (
    <div className="flex flex-col gap-6">
      {failed && <p role="alert" className="rounded-md border border-orange-300 bg-orange-50 px-4 py-2">{t.stale}</p>}
      {/* With nothing to watch there is nothing to report. */}
      {page.groups.length > 0 && <BannerBar banner={page.banner} language={language} />}
      <Notices language={language} incidents={page.incidents} maintenance={page.maintenance} />
      {page.groups.length === 0 && <p className="text-slate-500">{t.noServices}</p>}
      {page.groups.map((g, i) => (
        <section key={i}>
          {g.name && <h2 className="mb-2 text-lg font-semibold break-words">{g.name}</h2>}
          <ul className={list}>
            {g.services.map((s) => {
              const days = past?.services[s.id]
              return (
                <li key={s.id} className={row}>
                  {s.view === 'history'
                    ? <Link className="min-w-0 flex-1 font-medium break-words hover:underline" to={`/services/${s.id}`}>{s.name}</Link>
                    : <span className="min-w-0 flex-1 font-medium break-words">{s.name}</span>}
                  <StatusBadge status={s.maintenance ? maintenanceLook : page.statuses.find((x) => x.id === s.status)} language={language} />
                  {s.view === 'history' && days && <div className="basis-full"><DayBars t={t} days={days.days} uptime={days.uptime} /></div>}
                </li>
              )
            })}
          </ul>
        </section>
      ))}
      {page.groups.length > 0 && <Link className="self-start text-sm underline" to="/events">{t.history.past}</Link>}
    </div>
  )
}

/** Everything the administrator can change, one tab at a time. */
export function AdminView({ language, version, onSessionLost }: { language: Language; version: string; onSessionLost: () => void }) {
  const t = languages[language]
  const [config, setConfig] = useState<Config>()
  const [live, setLive] = useState<LiveState>()
  const [agents, setAgents] = useState<Agent[]>([])
  const [editing, setEditing] = useState<Service>()
  const [error, setError] = useState<ErrorCode>()
  const [offline, setOffline] = useState(false)
  const params = useParams()
  const place = adminPlace(params.tab, params.item)
  const at = 'tab' in place ? place.tab : undefined
  // A form and a complaint belong to the tab they were raised on.
  useEffect(() => {
    setEditing(undefined)
    setError(undefined)
  }, [at])

  const reload = useCallback(async () => {
    try {
      setConfig(await request<Config>('GET', '/api/config'))
    } catch (err) {
      if (errorCode(err) === 'unauthorized') onSessionLost()
      else setError(errorCode(err))
    }
  }, [onSessionLost])

  useEffect(() => {
    const stream = new EventSource('/api/stream')
    stream.addEventListener('agents', (e) => setAgents(JSON.parse(e.data)))
    stream.addEventListener('state', (e) => {
      setLive(JSON.parse(e.data))
      setOffline(false)
    })
    // Also after a reconnect: the configuration may have changed meanwhile.
    stream.onopen = () => void reload()
    // A broken stream means either a lost session or an unreachable aggregator.
    let retry: number | undefined
    stream.onerror = () => {
      request<{ loggedIn: boolean }>('GET', '/api/state')
        .then((s) => !s.loggedIn && onSessionLost())
        .catch(() => setOffline(true))
      // The browser stops retrying after an HTTP error; start over when the server is back.
      if (stream.readyState === EventSource.CLOSED) retry = window.setTimeout(onSessionLost, 3000)
    }
    return () => {
      clearTimeout(retry)
      stream.close()
    }
  }, [onSessionLost, reload])

  const act: Act = async (action) => {
    setError(undefined)
    try {
      await action()
    } catch (err) {
      setError(errorCode(err))
    }
    await reload()
  }

  if ('redirect' in place) return <Navigate to={place.redirect} replace />
  if (!config || !live) return <p>{offline ? t.errors.network : error ? t.errors[error] : t.loading}</p>

  const noData = config.statuses.find((s) => s.builtin === 'nodata')
  const sections = [{ id: 0, name: '' }, ...config.groups]
  const ids = config.services.map((s) => s.id)

  const tabClass = ({ isActive }: { isActive: boolean }) =>
    `rounded-md px-3 py-2 text-sm font-medium whitespace-nowrap ${isActive ? 'bg-slate-200' : 'hover:bg-slate-100'}`

  return (
    <div className="flex flex-col gap-6 md:flex-row md:items-start">
      <nav aria-label={t.sections} className="flex gap-1 overflow-x-auto md:w-44 md:flex-none md:flex-col">
        {adminTabs.map((tab) => <NavLink key={tab} to={`/admin/${tab}`} className={tabClass}>{t.tabs[tab]}</NavLink>)}
      </nav>
      <div className="flex min-w-0 flex-1 flex-col gap-6">
        {offline && <p role="alert" className="rounded-md border border-orange-300 bg-orange-50 px-4 py-2">{t.stale}</p>}
        {config.services.length > 0 && <BannerBar banner={live.banner} language={language} />}
        {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}

        {place.tab === 'services' && (place.item
          ? <ServiceHistoryPage key={place.item} id={place.item} language={language} onSessionLost={onSessionLost} />
          : (
            <>
              {config.services.length === 0 && <p className="text-slate-500">{t.noServices}</p>}
              {sections.map((g) => {
                const own = config.services.filter((s) => s.group === g.id)
                if (own.length === 0) return null
                return (
                  <section key={g.id}>
                    {g.name && <h2 className="mb-2 text-lg font-semibold break-words">{g.name}</h2>}
                    <ul className={list}>
                      {own.map((s, i) => {
                        const state = live.services.find((x) => x.id === s.id)
                        const status = state?.maintenance ? maintenanceLook : config.statuses.find((x) => x.id === state?.status) ?? noData
                        // Order is one list for all services; moving swaps two neighbours of the same group.
                        const move = (by: -1 | 1) =>
                          void act(() => request('POST', '/api/order/services', { ids: swapped(ids, ids.indexOf(s.id), ids.indexOf(own[i + by].id)) }))
                        return (
                          <li key={s.id} className={row}>
                            <div className="min-w-0 flex-1 basis-full sm:basis-0">
                              <Link className="font-medium break-words hover:underline" to={`/admin/services/${s.id}`}>{s.name}</Link>
                              {s.checks.some((c) => !c.agent) && <div className="text-sm text-orange-700">{t.noAgentMark}</div>}
                            </div>
                            <StatusBadge status={status} language={language} />
                            <span className="ml-auto flex gap-1">
                              <Arrows t={t} name={s.name} first={i === 0} last={i === own.length - 1} onMove={move} />
                              <button className="button-quiet" aria-label={`${t.settings}: ${s.name}`} onClick={() => setEditing(s)}>⚙</button>
                            </span>
                          </li>
                        )
                      })}
                    </ul>
                  </section>
                )
              })}
              <button className="button self-start" onClick={() => setEditing({ id: 0, name: '', group: 0, rule: 'all', view: 'history', checks: [newCheck(agents[0]?.Name)] })}>
                {t.addService}
              </button>
              <Groups t={t} groups={config.groups} act={act} />
            </>
          ))}
        {place.tab === 'incidents' && <IncidentsSection language={language} services={config.services} />}
        {place.tab === 'statuses' && <Statuses language={language} statuses={config.statuses} act={act} onSaved={() => void reload()} />}
        {place.tab === 'agents' && (place.item
          ? <AgentPage key={place.item} name={place.item} language={language} onSessionLost={onSessionLost} />
          : <Agents t={t} locale={language} version={version} agents={agents} services={config.services} onChanged={() => void reload()} />)}
        {place.tab === 'notifications' && (
          <>
            <Notifications language={language} />
            <MailSection language={language} />
          </>
        )}
        {place.tab === 'settings' && (
          <>
            <HistorySection language={language} />
            <BackupSection language={language} onRestored={() => void reload()} />
            <VersionSection language={language} version={version} />
          </>
        )}
      </div>

      {editing && (
        <ServicePanel key={editing.id} language={language} service={editing} config={config} agents={agents}
          live={live.services.find((s) => s.id === editing.id)?.checks ?? []}
          onClose={() => setEditing(undefined)}
          onSaved={() => { setEditing(undefined); void reload() }} />
      )}
    </div>
  )
}
