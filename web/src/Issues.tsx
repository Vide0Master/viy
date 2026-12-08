import { IconBell, IconBrandTelegram, IconCpu, IconDatabaseOff, IconDeviceFloppy, IconGauge, IconMail, IconPlugConnectedX, IconSettingsExclamation, IconShieldLock, IconShieldX, IconVersions, type Icon } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { errorCode, request, type ErrorCode, type IssueKind, type Issues, type Limits } from './api'
import { NumberField } from './Controls'
import { languages, type Language } from './i18n'
import { bySeverity, issueText, severity, type Severity } from './rules'

// What the trouble is about; the words say the rest.
const icons: Record<IssueKind, Icon> = {
  agentOffline: IconPlugConnectedX, agentBlocked: IconShieldX, agentAddress: IconShieldLock, agentSettings: IconSettingsExclamation,
  disk: IconDeviceFloppy, memory: IconCpu, cpu: IconGauge, agentVersion: IconVersions, mail: IconMail, push: IconBell, telegram: IconBrandTelegram, backup: IconDatabaseOff,
}

const inks: Record<Severity, string> = { critical: 'text-red-700', warning: 'text-orange-700', notice: 'text-yellow-700' }

/** What is wrong now, and when a filling server counts. */
export function IssuesSection({ language, data, onSaved }: { language: Language; data: Issues; onSaved: () => void }) {
  const t = languages[language]
  const w = t.issues
  return (
    <div className="flex flex-col gap-4">
      <section className="flex flex-col gap-3">
        <h2 className="text-lg font-semibold">{t.tabs.issues}</h2>
        {data.issues.length === 0 && <p className="text-slate-500">{w.none}</p>}
        {data.issues.length > 0 && (
          <ul className="card divide-y divide-slate-200">
            {bySeverity(data.issues).map((i) => {
              const Picture = icons[i.kind]
              const level = severity(i)
              const ink = inks[level]
              return (
                <li key={`${i.kind}/${i.subject}`} className="flex items-center gap-3 px-4 py-3">
                  <Picture aria-hidden="true" className={`size-6 shrink-0 ${ink}`} />
                  <div className="min-w-0">
                    <div className="font-medium break-words">
                      {i.subject
                        ? <Link className="hover:underline" to={`/admin/agents/${encodeURIComponent(i.subject)}`}>{issueText(w.kinds[i.kind], i)}</Link>
                        : issueText(w.kinds[i.kind], i)}
                    </div>
                    <div className="text-sm text-slate-500"><span className={`font-medium ${ink}`}>{w.levels[level]}</span> · {w.since} {new Date(i.since).toLocaleString(language)}</div>
                  </div>
                </li>
              )
            })}
          </ul>
        )}
        <p className="text-sm text-slate-500">{w.telegramHint}</p>
      </section>
      <LimitsForm language={language} start={data.limits} onSaved={onSaved} />
    </div>
  )
}

function LimitsForm({ language, start, onSaved }: { language: Language; start: Limits; onSaved: () => void }) {
  const t = languages[language]
  const w = t.issues
  const [values, setValues] = useState(start)
  const [saved, setSaved] = useState(false)
  const [error, setError] = useState<ErrorCode>()

  async function save(e: FormEvent) {
    e.preventDefault()
    setError(undefined)
    try {
      await request('PUT', '/api/issues/limits', values)
      setSaved(true)
      onSaved()
    } catch (err) {
      setError(errorCode(err))
    }
  }

  const field = (key: keyof Limits) => (
    <label className="flex flex-col gap-1 text-sm">
      {w[key]}
      <NumberField min={0} max={100} value={values[key]} onChange={(e) => { setSaved(false); setValues({ ...values, [key]: Number(e.target.value) }) }} />
    </label>
  )

  return (
    <section className="card flex flex-col gap-3 p-4">
      <h2 className="text-lg font-semibold">{w.warnAt}</h2>
      <form onSubmit={save} noValidate className="flex flex-wrap items-end gap-3">
        {field('disk')}
        {field('memory')}
        {field('cpu')}
        <button className="button">{saved ? t.history.saved : t.save}</button>
      </form>
      <span className="text-sm text-slate-500">{w.warnHint}</span>
      {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}
    </section>
  )
}
