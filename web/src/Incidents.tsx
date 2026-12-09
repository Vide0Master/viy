import { IconBulb, IconCircleCheck, IconEye, IconFlag, IconSearch } from '@tabler/icons-react'
import { useEffect, useState } from 'react'
import { type PublicIncident, type PublicMaintenance } from './api'
import { Follow, type Ways } from './Follow'
import { languages, type Language } from './i18n'
import { duration } from './rules'
import { ServiceChips } from './ServiceArt'
import { tag } from './clock'

const when = (ms: number, language: Language) => new Date(ms).toLocaleString(tag(language), { dateStyle: 'medium', timeStyle: 'short' })

/** The time now, refreshed often enough for a count of minutes. */
function useNow(): number {
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 15000)
    return () => clearInterval(timer)
  }, [])
  return now
}

export const stageIcons = { reported: IconFlag, investigating: IconSearch, identified: IconBulb, monitoring: IconEye, resolved: IconCircleCheck }

/** A title with what the clock says about it, as a pill at the other side. */
function Head({ title, badge, tone }: { title: string; badge?: string; tone: string }) {
  return (
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
      <h3 className="min-w-0 flex-1 text-base font-semibold break-words">{title}</h3>
      {badge && <span className={`rounded-full px-2.5 py-0.5 text-xs font-medium tabular-nums ${tone}`}>{badge}</span>}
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
    <article className={`card flex flex-col gap-3 px-4 py-3 text-sm ${open ? 'glow [--glow:var(--color-orange-500)]' : ''}`}>
      <Head title={incident.title} badge={`${open ? t.incidents.lasting : t.incidents.lasted} ${duration((open ? now : incident.updates[0].at) - began, t.incidents.units)}`}
        tone={open ? 'bg-orange-500/15 text-orange-700' : 'bg-green-600/15 text-green-700'} />
      <ServiceChips services={incident.services} language={language} />
      <ol className="ml-2.5 flex flex-col gap-3 border-l-2 border-slate-200 pl-5">
        {incident.updates.map((u, i) => {
          const Icon = stageIcons[u.stage]
          return (
            // The newest says how things are; the earlier ones step back.
            <li key={i} className="relative break-words">
              <span className={`absolute top-0 -left-8 grid size-[1.4rem] place-items-center rounded-full bg-card ${i ? 'text-slate-500' : open ? 'text-orange-700' : 'text-green-700'}`}>
                <Icon aria-hidden="true" className="size-4" />
              </span>
              <div className="flex flex-wrap items-baseline justify-between gap-x-3">
                <span className={i ? '' : 'font-semibold'}>{t.incidents.stages[u.stage]}</span>
                <time className="text-xs text-slate-500 tabular-nums" dateTime={new Date(u.at).toISOString()}>{when(u.at, language)}</time>
              </div>
              {u.text && <p className={`whitespace-pre-line ${i ? 'text-slate-600' : ''}`}>{u.text}</p>}
            </li>
          )
        })}
      </ol>
      {follow && open && <Follow kind="incident" id={incident.id} ways={follow} language={language} />}
    </article>
  )
}

function MaintenanceNotice({ maintenance: m, language, follow }: { maintenance: PublicMaintenance; language: Language; follow?: Ways }) {
  const t = languages[language]
  const now = useNow()
  const ongoing = m.start <= now
  const badge = !ongoing ? `${t.incidents.startsIn} ${duration(m.start - now, t.incidents.units)}`
    : m.end ? `${t.incidents.left} ${duration(m.end - now, t.incidents.units)}` : t.incidents.ongoing
  return (
    <article className="card glow flex flex-col gap-3 px-4 py-3 text-sm [--glow:var(--color-accent)]">
      <Head title={m.title || t.incidents.maintenance} badge={badge} tone="badge-accent" />
      <p className="-mt-2 text-xs text-slate-500 tabular-nums">
        {when(m.start, language)} – {m.end ? when(m.end, language) : t.incidents.untilFinished}
        {m.extended && <span className="font-medium text-orange-700"> · {t.incidents.extended}</span>}
      </p>
      <p className="break-words whitespace-pre-line">{m.description}</p>
      {m.message && <p className="font-medium break-words whitespace-pre-line">{m.message}</p>}
      {ongoing && m.end > 0 && (
        <progress className="block h-1.5 w-full" max={m.end - m.start} value={now - m.start} aria-label={t.incidents.left} />
      )}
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
