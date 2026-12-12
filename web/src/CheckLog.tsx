import { type LogEntry } from './api'
import { tag } from './clock'
import { languages, type Language } from './i18n'
import { usePolled } from './History'
import { foldRepeats } from './rules'

const marks = { ok: 'bg-emerald-500/20 text-emerald-700 dark:text-emerald-300', warn: 'bg-amber-500/20 text-amber-700 dark:text-amber-300', error: 'bg-red-500/20 text-red-700 dark:text-red-300' }

/** The runs of one check as a log, newest first; runs that came out alike are one line. For administrators only. */
export function CheckLog({ id, language, onLost }: { id: number; language: Language; onLost?: () => void }) {
  const t = languages[language].history
  const { data } = usePolled<LogEntry[]>(`/api/checks/${id}/log`, 5, onLost)
  const rows = foldRepeats(data ?? []).reverse()
  const time = (at: number) => new Date(at).toLocaleTimeString(tag(language))
  return (
    <div className="absolute inset-0 overflow-y-auto text-sm" role="log" aria-label={t.log}>
      {data && rows.length === 0 && <p className="text-slate-500">{t.logEmpty}</p>}
      <ul className="divide-y divide-slate-500/15">
        {rows.map((r) => (
          <li key={r.from} className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 py-1.5">
            <span className={`w-14 rounded px-1.5 py-0.5 text-center text-xs font-semibold ${marks[r.level]}`}>{t.levels[r.level]}</span>
            <time className="text-slate-500 tabular-nums" dateTime={new Date(r.to).toISOString()}>
              {r.count > 1 ? `${time(r.from)} – ${time(r.to)}` : time(r.to)}
            </time>
            {r.count > 1 && <span className="text-xs text-slate-500">{t.logTimes.replace('{n}', String(r.count))}</span>}
            {r.reason && <span>{t.reasons[r.reason as keyof typeof t.reasons] ?? t.reasons.other}{r.code ? ` (${r.code})` : ''}</span>}
            {r.level !== 'error' && <span className="text-slate-500 tabular-nums">{r.ms} {languages[language].ms}</span>}
            {r.error && <span className="basis-full text-xs break-words text-slate-500">{r.error}</span>}
          </li>
        ))}
      </ul>
    </div>
  )
}
