import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { ApiError, errorCode, request, type Agent, type Check, type CheckState, type Config, type ErrorCode, type Override, type Service } from './api'
import { NumberField, Segmented } from './Controls'
import { ConfirmButton } from './Groups'
import { languages, type Language } from './i18n'
import { ImageField } from './ImageField'
import { LocalizedInput } from './LocalizedInput'
import { leave } from './leave'
import { daysLeft, memorySize } from './rules'
import { StatusBadge, statusName } from './StatusBadge'

export const newCheck = (agent = ''): Check =>
  ({ type: 'http', target: '', agent, interval: 30, timeout: 5, expectCode: 0, skipVerify: false, expect: '', record: 'A', resolver: '' })

const placeholders = { http: 'https://example.com/health', tcp: 'example.com:5432', tls: 'example.com:465', dns: 'example.com', docker: 'web' }
const records = ['A', 'AAAA', 'CNAME', 'MX', 'TXT', 'NS']

type Props = {
  language: Language
  service: Service
  config: Config
  agents: Agent[]
  live: CheckState[]
  onClose: () => void
  onSaved: () => void
  onChanged: () => Promise<void> // a picture was saved; the panel stays open
}

export function ServicePanel({ language, service, config, agents, live, onClose, onSaved, onChanged }: Props) {
  const t = languages[language]
  const dialog = useRef<HTMLDialogElement>(null)
  const close = () => void leave(dialog.current).then(onClose)
  const [draft, setDraft] = useState(service)
  const [error, setError] = useState<{ code: ErrorCode; field: string }>()
  const [busy, setBusy] = useState(false)
  const stored = config.services.find((s) => s.id === service.id)
  useEffect(() => {
    if (!dialog.current?.open) dialog.current?.showModal()
  }, [])

  const set = (change: Partial<Service>) => {
    setError(undefined)
    setDraft((d) => ({ ...d, ...change }))
  }
  const setCheck = (i: number, change: Partial<Check>) =>
    set({ checks: draft.checks.map((c, j) => (j === i ? { ...c, ...change } : c)) })

  function setOverride(i: number, status: number, change: Override) {
    const own: Record<string, Override> = draft.checks[i].overrides ?? {}
    const next: Override = { ...own[status], ...change }
    const overrides: Record<string, Override> = { ...own, [status]: next }
    if (!next.count && !next.ms && !next.codes && !next.days) delete overrides[status]
    setCheck(i, { overrides })
  }

  async function send(action: () => Promise<unknown>) {
    setBusy(true)
    setError(undefined)
    try {
      await action()
      await leave(dialog.current)
      onSaved()
    } catch (err) {
      setError({ code: errorCode(err), field: err instanceof ApiError ? err.field : '' })
    } finally {
      setBusy(false)
    }
  }

  function save(e: FormEvent) {
    e.preventDefault()
    void send(() => (draft.id ? request('PUT', `/api/services/${draft.id}`, draft) : request('POST', '/api/services', draft)))
  }

  // The server names the refused value; show the explanation right under it.
  const hint = (field: string) => {
    if (error?.field !== field) return null
    const last = field.split('.').pop() as keyof typeof t.fields
    return <span role="alert" className="text-sm text-red-700">{t.fields[last] ?? t.fields.other}</span>
  }

  const field = (label: string, name: string, control: ReactNode) => (
    <label className="flex min-w-0 flex-col gap-1">
      <span className="text-sm font-medium">{label}</span>
      {control}
      {hint(name)}
    </label>
  )

  const number = (value: number | undefined, change: (n: number) => void) => (
    <NumberField value={value || ''} onChange={(e) => change(Number(e.target.value))} />
  )

  return (
    <dialog ref={dialog} onClose={onClose} onCancel={(e) => { e.preventDefault(); close() }} aria-label={t.settings}
      className="glass fixed inset-y-2 right-2 left-auto m-0 h-auto max-h-none w-[calc(100%-1rem)] max-w-md overflow-y-auto rounded-3xl bg-card/85 p-5 text-slate-800 backdrop:bg-slate-900/30">
      <form onSubmit={save} noValidate className="flex flex-col gap-4">
        <div className="flex items-center gap-2">
          <h2 className="min-w-0 flex-1 text-lg font-semibold break-words">{service.id ? service.name : t.newService}</h2>
          <button type="button" className="button-quiet" aria-label={t.close} onClick={close}>✕</button>
        </div>
        <div className="flex flex-col gap-1">
          <LocalizedInput t={t} label={t.serviceName} value={draft.name} translations={draft.translations} onChange={set} />
          {hint('name')}
          {hint('translations')}
        </div>
        <div className="flex flex-col gap-2">
          <span className="text-sm font-medium">{t.art.title}</span>
          <div className="flex flex-wrap gap-2">
            <Segmented label={t.art.title} value={draft.art ?? 'logo'} options={[['logo', t.art.logo], ['banner', t.art.banner]]}
              onChange={(art) => set({ art, side: art === 'logo' && draft.side === 'center' ? 'left' : draft.side })} />
            <Segmented label={t.art.side} value={draft.side ?? 'left'}
              options={draft.art === 'banner' ? [['left', t.art.left], ['center', t.art.center], ['right', t.art.right]] : [['left', t.art.left], ['right', t.art.right]]}
              onChange={(side) => set({ side })} />
          </div>
          {hint('art')}
          {hint('side')}
        </div>
        {stored && ([['service', t.art.picture], ['serviceDark', t.art.pictureDark]] as const).map(([prefix, label]) => (
          <ImageField key={prefix} language={language} kind={`${prefix}-${stored.id}`} label={label}
            version={prefix === 'service' ? stored.logo : stored.logoDark} aspects={draft.art === 'banner' ? [4] : [1]} longest={draft.art === 'banner' ? 1600 : 512} onSaved={onChanged} />
        ))}
        {field(t.group, 'group', (
          <select className="input" value={draft.group} onChange={(e) => set({ group: Number(e.target.value) })}>
            <option value={0}>{t.noGroup}</option>
            {config.groups.map((g) => <option key={g.id} value={g.id}>{g.name}</option>)}
          </select>
        ))}
        {draft.checks.length > 1 && (
          <div className="flex flex-col gap-1">
            <span className="text-sm font-medium">{t.rule}</span>
            <Segmented label={t.rule} value={draft.rule} options={[['all', t.ruleAll], ['any', t.ruleAny]]} onChange={(rule) => set({ rule })} />
            {hint('rule')}
          </div>
        )}

        <div className="flex flex-col gap-1">
          <span className="text-sm font-medium">{t.history.view}</span>
          <Segmented label={t.history.view} value={draft.view} options={[['history', t.history.viewHistory], ['status', t.history.viewStatus]]} onChange={(view) => set({ view })} />
          {hint('view')}
        </div>

        {draft.checks.map((c, i) => {
          const at = `checks.${i}`
          const seen = live.find((s) => s.id === c.id)
          return (
            <fieldset key={c.id ?? `new-${i}`} className="flex min-w-0 flex-col gap-3 rounded-xl border border-slate-200 p-3">
              <legend className="px-1 font-semibold">{t.check} {i + 1}</legend>
              {hint(`${at}.id`)}
              {field(t.type, `${at}.type`, (
                <select className="input" value={c.type} onChange={(e) => setCheck(i, { type: e.target.value as Check['type'], record: c.record || 'A' })}>
                  <option value="http">HTTP</option>
                  <option value="tcp">TCP</option>
                  <option value="tls">TLS</option>
                  <option value="dns">DNS</option>
                  <option value="docker">Docker</option>
                </select>
              ))}
              {field(t.target, `${at}.target`, (
                <>
                  <input className="input font-mono text-sm" value={c.target} onChange={(e) => setCheck(i, { target: e.target.value })}
                    placeholder={placeholders[c.type]} />
                  <span className="text-sm text-slate-500">{c.type === 'docker' ? t.dockerHint : t.targetHint}</span>
                </>
              ))}
              {c.type === 'dns' && (
                <>
                  {field(t.record, `${at}.record`, (
                    <select className="input" value={c.record} onChange={(e) => setCheck(i, { record: e.target.value })}>
                      {records.map((r) => <option key={r} value={r}>{r}</option>)}
                    </select>
                  ))}
                  {field(t.expectValue, `${at}.expect`, <input className="input font-mono text-sm" value={c.expect} onChange={(e) => setCheck(i, { expect: e.target.value })} />)}
                  {field(t.resolver, `${at}.resolver`, <input className="input font-mono text-sm" value={c.resolver} placeholder="1.1.1.1" onChange={(e) => setCheck(i, { resolver: e.target.value })} />)}
                </>
              )}
              {c.type === 'tls' && field(t.expectBanner, `${at}.expect`, <input className="input font-mono text-sm" value={c.expect} onChange={(e) => setCheck(i, { expect: e.target.value })} />)}
              {field(t.agent, `${at}.agent`, (
                <select className="input" value={c.agent} onChange={(e) => setCheck(i, { agent: e.target.value })}>
                  <option value="">{t.noAgent}</option>
                  {agents.map((a) => <option key={a.Name} value={a.Name}>{a.Name}</option>)}
                </select>
              ))}
              <div className="grid grid-cols-2 items-end gap-3">
                {field(t.interval, `${at}.interval`, number(c.interval, (n) => setCheck(i, { interval: n })))}
                {field(t.timeout, `${at}.timeout`, number(c.timeout, (n) => setCheck(i, { timeout: n })))}
              </div>
              {c.type === 'http' && field(t.expectCode, `${at}.expectCode`, number(c.expectCode, (n) => setCheck(i, { expectCode: n })))}
              {(c.type === 'http' || c.type === 'tls') && (
                <label className="flex items-center gap-2 text-sm">
                  <input type="checkbox" checked={c.skipVerify} onChange={(e) => setCheck(i, { skipVerify: e.target.checked })} />
                  {t.skipVerify}
                </label>
              )}
              <details open={error?.field === `${at}.overrides` || undefined}>
                <summary className="cursor-pointer text-sm font-medium">{t.thresholds}</summary>
                {hint(`${at}.overrides`)}
                {config.statuses.filter((s) => s.builtin !== 'nodata' && s.builtin !== 'maintenance').map((s) => {
                  const own = c.overrides?.[s.id]
                  const label = statusName(s, language)
                  return (
                    <div key={s.id} className="mt-3 flex flex-col gap-1">
                      <StatusBadge status={s} language={language} />
                      <div className="grid grid-cols-2 items-end gap-3">
                        <label className="flex flex-col text-sm">
                          {t.times}
                          <NumberField aria-label={`${label}: ${t.times}`} value={own?.count || ''}
                            placeholder={String(s.condition.count)} onChange={(e) => setOverride(i, s.id, { count: Number(e.target.value) })} />
                        </label>
                        {s.condition.kind === 'slower' && (
                          <label className="flex flex-col text-sm">
                            {t.slowerThan}
                            <NumberField aria-label={`${label}: ${t.slowerThan}`} value={own?.ms || ''}
                              placeholder={String(s.condition.ms)} onChange={(e) => setOverride(i, s.id, { ms: Number(e.target.value) })} />
                          </label>
                        )}
                        {s.condition.kind === 'expiring' && (
                          <label className="flex flex-col text-sm">
                            {t.days}
                            <NumberField aria-label={`${label}: ${t.days}`} value={own?.days || ''}
                              placeholder={String(s.condition.days)} onChange={(e) => setOverride(i, s.id, { days: Number(e.target.value) })} />
                          </label>
                        )}
                        {s.condition.kind === 'code' && (
                          <label className="flex flex-col text-sm">
                            {t.codes}
                            <input className="input" aria-label={`${label}: ${t.codes}`} value={own?.codes ?? ''}
                              placeholder={s.condition.codes} onChange={(e) => setOverride(i, s.id, { codes: e.target.value })} />
                          </label>
                        )}
                      </div>
                    </div>
                  )
                })}
              </details>
              {c.id && (
                <div className="rounded-lg bg-slate-50 p-2 text-sm">
                  <span className="font-medium">{t.lastResult}: </span>
                  {seen?.last ? (
                    <span className="break-words">
                      {seen.last.ok ? t.passed : t.failed} · {Math.round(seen.last.latencyNs / 1e6)} {t.ms}
                      {seen.last.code ? ` · ${t.code} ${seen.last.code}` : ''} · {new Date(seen.last.at).toLocaleTimeString(language)}
                      {seen.last.certExpires && ` · ${t.certificateDays}: ${daysLeft(seen.last.certExpires, Date.now())}`}
                      {seen.last.container && (
                        <span className="block">
                          {seen.last.container.state} · {t.restarts}: {seen.last.container.restarts} · CPU {Math.round(seen.last.container.cpuPercent * 10) / 10}% · {memorySize(seen.last.container.memoryBytes)}
                        </span>
                      )}
                      {seen.last.error && <span className="block text-red-700">{seen.last.error}</span>}
                    </span>
                  ) : t.noResult}
                </div>
              )}
              <button type="button" className="button-quiet self-start" onClick={() => set({ checks: draft.checks.filter((_, j) => j !== i) })}>{t.removeCheck}</button>
            </fieldset>
          )
        })}
        {hint('checks')}
        <button type="button" className="button-quiet self-start" onClick={() => set({ checks: [...draft.checks, newCheck(agents[0]?.Name)] })}>{t.addCheck}</button>

        {error && <p role="alert" className="text-red-700">{t.errors[error.code]}</p>}
        <div className="flex flex-wrap gap-2">
          <button className="button" disabled={busy}>{t.save}</button>
          <button type="button" className="button-quiet" onClick={onClose}>{t.cancel}</button>
          {draft.id !== 0 && (
            <ConfirmButton t={t} label={t.remove} question={t.removeService} onYes={() => void send(() => request('DELETE', `/api/services/${draft.id}`))} />
          )}
        </div>
      </form>
    </dialog>
  )
}
