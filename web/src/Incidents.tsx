import { useEffect, useState } from 'react'
import { type PublicIncident, type PublicMaintenance } from './api'
import { Follow, type Ways } from './Follow'
import { languages, type Language } from './i18n'
import { duration } from './rules'
import { ServiceChips } from './ServiceArt'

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

export function IncidentCard({ incident, language, follow }: { incident: PublicIncident; language: Language; follow?: Ways }) {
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
