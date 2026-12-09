import { IconArrowDown, IconHistory } from '@tabler/icons-react'
import { useCallback, useEffect, useState, useLayoutEffect, useRef } from 'react'
import { Link, Navigate, NavLink, useParams, useLocation } from 'react-router'
import { Agents, ConnectionSection } from './Agents'
import { IssuesSection } from './Issues'
import { BackupSection } from './Backup'
import { errorCode, request, type Agent, type Issues, type Banner, type Config, type ErrorCode, type LiveState, type PublicHistory, type PublicPage, type Service, type Appearance } from './api'
import { AppearanceSection } from './Appearance'
import { DayBars } from './DayBars'
import { ChevronIcon } from './Icons'
import { ServicesTab } from './ServicesTab'
import type { Act } from './Groups'
import { AgentPage, HistorySection, ServiceHistoryPage, usePolled } from './History'
import { Notices } from './Incidents'
import { IncidentsSection } from './IncidentsAdmin'
import { TagsSection } from './Tags'
import { MailSection } from './Mail'
import { languages, type Language } from './i18n'
import { Notifications, PushSection } from './Notifications'
import { newCheck, ServicePanel } from './ServicePanel'
import { StatusBadge, StatusIcon } from './StatusBadge'
import { Statuses } from './Statuses'
import { VersionSection } from './Updates'
import { ServiceGlow, ServiceName } from './ServiceArt'
import { adminPlace, adminTabs, named } from './rules'

const bannerLook: Record<Banner, { icon: string; color: string }> = {
  ok: { icon: 'check', color: '#16a34a' }, degraded: { icon: 'warning', color: '#d97706' }, partial: { icon: 'warning', color: '#ea580c' },
  major: { icon: 'cross', color: '#dc2626' }, nodata: { icon: 'question', color: '#64748b' }, maintenance: { icon: 'wrench', color: '#2563eb' },
}

// A tint and an icon carry the colour; the words stay in the colour of the text.
function BannerBar({ banner, language, events = 0 }: { banner: Banner; language: Language; events?: number }) {
  const { icon, color } = bannerLook[banner]
  return (
    <div className="card flex flex-wrap items-center gap-4 px-5 py-4 text-xl font-semibold" style={{ backgroundImage: `linear-gradient(100deg, ${color}2e, ${color}0a)` }}>
      <span className="grid size-11 flex-none place-items-center rounded-full" style={{ background: `${color}26` }}><StatusIcon icon={icon} color={color} /></span>
      <span className="min-w-0 flex-1 break-words">{languages[language].banners[banner]}</span>
      {events > 0 && <a href="#events" className="button-quiet inline-flex items-center gap-1.5 font-medium whitespace-nowrap">{languages[language].incidents.events}: {events}<IconArrowDown aria-hidden="true" className="size-4" /></a>}
    </div>
  )
}

const list = 'appear divide-y divide-slate-200'
const row = 'arted relative flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3'

/** What anybody sees. */
export function PublicView({ language }: { language: Language }) {
  const t = languages[language]
  const [page, setPage] = useState<PublicPage>()
  const [failed, setFailed] = useState(false)
  const [chosen, setChosen] = useState<Record<number, boolean>>({})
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

  if (!page) return <p data-loading={!failed || undefined} role={failed ? 'alert' : undefined}>{failed ? t.errors.network : t.loading}</p>
  // A resolved incident is still told about below, but is no longer an event.
  const events = page.incidents.filter((i) => i.updates[0].stage !== 'resolved').length + page.maintenance.length
  return (
    <div className="flex flex-col gap-6">
      {failed && <p role="alert" className="rounded-xl border border-orange-300 bg-orange-50 px-4 py-2">{t.stale}</p>}
      {!past && <span data-loading hidden />}
      {/* With nothing to watch there is nothing to report. */}
      {page.groups.length > 0 && <BannerBar banner={page.banner} language={language} events={events} />}
      {page.groups.length === 0 && <p className="text-slate-500">{t.noServices}</p>}
      {page.groups.map((g) => {
        const shown = !g.name || (chosen[g.id] ?? g.open)
        const summary = bannerLook[g.banner]
        return (
          <section key={g.id} className="card">
            {g.name && (
              <h2 className={`text-lg font-semibold ${shown ? 'border-b border-slate-200' : ''}`}>
                <button type="button" className="flex w-full cursor-pointer items-center gap-2 overflow-hidden px-4 py-3.5 text-left" aria-expanded={shown}
                  onClick={() => setChosen((c) => ({ ...c, [g.id]: !shown }))}>
                  <ChevronIcon open={shown} />
                  <span className="min-w-0 flex-1 break-words">{g.name}</span>
                  {/* Leaves past the edge of the card as the list opens, and comes back as it folds. */}
                  <span aria-hidden={shown} className={`flex flex-none items-center gap-1.5 text-sm font-medium motion-safe:transition-[translate,opacity] motion-safe:duration-250 ${shown ? 'translate-x-[calc(100%+1rem)] opacity-0' : ''}`}>
                    <StatusIcon icon={summary.icon} color={summary.color} />{t.groupStates[g.banner]}
                  </span>
                </button>
              </h2>
            )}
            {/* Kept in place while folded, so that it can open and close smoothly. */}
            <div className="fold" data-open={shown || undefined} inert={!shown}>
              <div className="min-h-0">
              <ul className={list}>
                {g.services.map((s) => {
                  const days = past?.services[s.id]
                  return (
                    <li key={s.id} data-plate={s.view === 'history' ? s.id : undefined} className={row}>
                      <ServiceGlow service={s} />
                      {s.view === 'history'
                        ? <Link className="min-w-0 flex-1 font-medium break-words hover:underline" to={`/services/${s.id}`}><ServiceName service={s}>{named(s, language)}</ServiceName></Link>
                        : <span className="min-w-0 flex-1 font-medium break-words"><ServiceName service={s}>{named(s, language)}</ServiceName></span>}
                      <StatusBadge status={page.statuses.find((x) => x.id === s.status)} language={language} />
                      {s.view === 'history' && days && <div className="basis-full"><DayBars language={language} statuses={past.statuses} days={days.days} uptime={days.uptime} /></div>}
                    </li>
                  )
                })}
              </ul>
              </div>
            </div>
          </section>
        )
      })}
      {page.incidents.length + page.maintenance.length > 0 && (
        <div id="events" className="flex scroll-mt-24 flex-col gap-6">
          <Notices language={language} incidents={page.incidents} maintenance={page.maintenance} follow={{ mail: page.subscriptions, push: page.push }} />
        </div>
      )}
      {page.groups.length > 0 && <Link className="button-quiet inline-flex items-center gap-1.5 self-start" to="/events"><IconHistory aria-hidden="true" className="size-4" />{t.history.past}</Link>}
    </div>
  )
}

const tabClass = ({ isActive }: { isActive: boolean }) =>
  `relative rounded-full px-3.5 py-2 text-sm font-medium whitespace-nowrap transition ${isActive ? 'text-on-accent' : 'hover:bg-slate-500/10'}`

/** The tabs of the panel. The highlight is a layer of its own under the words, so only it travels. */
function TabNav({ language, issues }: { language: Language; issues: number }) {
  const t = languages[language]
  const nav = useRef<HTMLElement>(null)
  const mark = useRef<HTMLSpanElement>(null)
  const { pathname } = useLocation()
  useLayoutEffect(() => {
    const put = () => {
      const chosen = nav.current!.querySelector<HTMLElement>('[aria-current="page"]')
      const m = mark.current!
      m.hidden = !chosen
      if (!chosen) return
      Object.assign(m.style, { translate: `${chosen.offsetLeft}px ${chosen.offsetTop}px`, width: `${chosen.offsetWidth}px`, height: `${chosen.offsetHeight}px` })
      // It appears where it belongs, and only later moves.
      void m.offsetWidth
      m.dataset.placed = ''
    }
    put()
    const resized = new ResizeObserver(put)
    resized.observe(nav.current!)
    return () => resized.disconnect()
  }, [pathname, language, issues])
  return (
    <nav ref={nav} aria-label={t.sections} className="glass relative flex flex-wrap gap-1 rounded-3xl p-1.5 md:sticky md:top-24 md:w-48 md:flex-none md:flex-col">
      <span ref={mark} aria-hidden="true" className="tab-mark absolute top-0 left-0 rounded-full bg-accent shadow-sm" />
      {adminTabs.map((tab) => <NavLink key={tab} to={`/admin/${tab}`} className={tabClass}>{t.tabs[tab]}
        {tab === 'issues' && issues > 0 && <span className="ml-2 inline-block min-w-5 rounded-full bg-orange-600 px-1.5 text-center text-xs text-white">{issues}</span>}
      </NavLink>)}
    </nav>
  )
}

/** Everything the administrator can change, one tab at a time. */
export function AdminView({ language, version, onSessionLost, look, onLookSaved }:
  { language: Language; version: string; onSessionLost: () => void; look?: Appearance; onLookSaved: () => Promise<void> }) {
  const t = languages[language]
  const [config, setConfig] = useState<Config>()
  const [live, setLive] = useState<LiveState>()
  const [agents, setAgents] = useState<Agent[]>([])
  const [editing, setEditing] = useState<Service>()
  const [error, setError] = useState<ErrorCode>()
  const [offline, setOffline] = useState(false)
  const [round, setRound] = useState(0)
  const wrong = usePolled<Issues>(`/api/issues?r=${round}`, 15).data
  // The poll empties itself while it asks again; the number on the tab should not blink.
  const [held, setHeld] = useState<Issues>()
  if (wrong && wrong !== held) setHeld(wrong)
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
  if (!config || !live) return <p data-loading={!offline && !error || undefined}>{offline ? t.errors.network : error ? t.errors[error] : t.loading}</p>


  return (
    <div className="flex flex-col gap-6 md:flex-row md:items-start">
      <TabNav language={language} issues={held?.issues.length ?? 0} />
      <div className="admin-content flex min-w-0 flex-1 flex-col gap-6">
        {offline && <p role="alert" className="rounded-xl border border-orange-300 bg-orange-50 px-4 py-2">{t.stale}</p>}
        {place.tab === 'services' && !place.item && config.services.length > 0 && <BannerBar banner={live.banner} language={language} />}
        {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}

        {place.tab === 'services' && (place.item
          ? <ServiceHistoryPage key={place.item} id={place.item} language={language} onSessionLost={onSessionLost}
              service={config.services.find((s) => String(s.id) === place.item)}
              status={config.statuses.find((x) => x.id === live.services.find((s) => String(s.id) === place.item)?.full) ?? config.statuses.find((x) => x.builtin === 'nodata')} />
          : <ServicesTab language={language} config={config} live={live} act={act} reload={reload} onEdit={setEditing}
              onAdd={() => setEditing({ id: 0, name: '', group: 0, rule: 'all', view: 'history', checks: [newCheck(agents[0]?.Name)] })} />)}
        {place.tab === 'incidents' && <IncidentsSection language={language} services={config.services} statuses={config.statuses} tags={config.tags} />}
        {place.tab === 'tags' && <TagsSection language={language} tags={config.tags} services={config.services} act={act} reload={reload} />}
        {place.tab === 'statuses' && <Statuses language={language} statuses={config.statuses} act={act} onSaved={() => void reload()} />}
        {place.tab === 'agents' && (place.item
          ? <AgentPage key={place.item} name={place.item} language={language} onSessionLost={onSessionLost} />
          : <Agents t={t} locale={language} version={version} agents={agents} services={config.services} onChanged={() => void reload()} />)}
        {place.tab === 'issues' && (held
          ? <IssuesSection language={language} data={held} onSaved={() => setRound((n) => n + 1)} />
          : <p>{t.loading}</p>)}
        {place.tab === 'notifications' && (
          <div className="panels flex flex-col gap-4">
            <Notifications language={language} />
            <MailSection language={language} />
            <PushSection language={language} />
          </div>
        )}
        {place.tab === 'appearance' && (look
          ? <div className="panels"><AppearanceSection language={language} look={look} onSaved={onLookSaved} /></div>
          : <p>{t.loading}</p>)}
        {place.tab === 'settings' && (
          <div className="panels flex flex-col gap-4">
            <HistorySection language={language} />
            <ConnectionSection t={t} />
            <BackupSection language={language} onRestored={() => { void reload(); void onLookSaved() }} />
            <VersionSection language={language} version={version} />
          </div>
        )}
      </div>

      {editing && (
        <ServicePanel key={editing.id} language={language} service={editing} config={config} agents={agents}
          live={live.services.find((s) => s.id === editing.id)?.checks ?? []} onChanged={reload}
          onClose={() => setEditing(undefined)}
          onSaved={() => { setEditing(undefined); void reload() }} />
      )}
    </div>
  )
}
