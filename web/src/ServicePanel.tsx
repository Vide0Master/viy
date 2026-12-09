import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Link } from 'react-router'
import { ApiError, errorCode, request, type Agent, type Check, type CheckState, type Config, type ErrorCode, type Override, type Service } from './api'
import { CheckFields } from './CheckFields'
import { Segmented } from './Controls'
import { ChevronIcon } from './Icons'
import { ConfirmButton } from './Groups'
import { languages, type Language } from './i18n'
import { ImageField } from './ImageField'
import { LocalizedInput } from './LocalizedInput'
import { leave } from './leave'
import { named, same, tabOf } from './rules'
import { ServiceName } from './ServiceArt'
import { choice } from './Window'
import { StatusBadge } from './StatusBadge'

export const newCheck = (agent = ''): Check =>
  ({ type: 'http', target: '', agent, interval: 30, timeout: 5, expectCode: 0, skipVerify: false, expect: '', record: 'A', resolver: '' })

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
  const [tab, setTab] = useState<ReturnType<typeof tabOf>>(service.id ? 'checks' : 'look')
  // One check is open at a time; a lone one needs no opening.
  const [shown, setShown] = useState(service.checks.length === 1 ? 0 : -1)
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
      const field = err instanceof ApiError ? err.field : ''
      setError({ code: errorCode(err), field })
      if (field) setTab(tabOf(field))
      if (field.startsWith('checks.')) setShown(Number(field.split('.')[1]))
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

  const before = (c: Check) => service.checks.find((o) => c.id && o.id === c.id)
  // Whether a value, named as the server names it, differs from what is saved. A new service has nothing saved.
  const changed = (name: string): true | undefined => {
    const [first, i, key] = name.split('.')
    if (!service.id) return undefined
    if (first !== 'checks') return !same(draft[first as keyof Service], service[first as keyof Service]) || undefined
    const check = draft.checks[Number(i)]
    const old = before(check)
    return (old && !same(check[key as keyof Check], old[key as keyof Check])) || undefined
  }
  const dirty = !same(draft, service)
  const removed = service.checks.filter((o) => !draft.checks.some((c) => c.id === o.id)).length
  const touched = !!service.id && {
    checks: !!changed('rule') || removed > 0 || draft.checks.some((c) => !before(c) || !same({ ...c, internal: false }, { ...before(c), internal: false })),
    look: ['name', 'translations', 'group'].some(changed),
    visitors: !!changed('view') || draft.checks.some((c) => before(c) && !same(c.internal, before(c)!.internal)),
  }
  const tabName = (name: ReturnType<typeof tabOf>) => t.visibility[name] + (touched && touched[name] ? ' •' : '')

  const field = (label: string, name: string, control: ReactNode) => (
    <label data-changed={changed(name)} className="flex min-w-0 flex-col gap-1">
      <span className="text-sm font-medium">{label}</span>
      {control}
      {hint(name)}
    </label>
  )

  const hidden = config.statuses.filter((s) => s.internal)
  // A row says only whether its check works; warnings such as slowness are not failures.
  const failing = (c: Check) => {
    const state = live.find((s) => s.id === c.id)
    if (!state?.last) return undefined
    return !state.last.ok || config.statuses.find((s) => s.id === state.status)?.effect === 'outage'
  }

  return (
    <dialog ref={dialog} onClose={onClose} onCancel={(e) => { e.preventDefault(); close() }} aria-label={t.settings}
      className="glass fixed inset-0 m-auto h-[min(46rem,calc(100dvh-2rem))] max-h-none w-[calc(100%-2rem)] max-w-2xl flex-col overflow-hidden rounded-3xl bg-card/85 p-0 text-slate-800 backdrop:bg-slate-900/40 open:flex max-sm:h-dvh max-sm:w-full max-sm:max-w-none max-sm:rounded-none">
      <form onSubmit={save} noValidate className="flex min-h-0 flex-1 flex-col">
        <div className="flex flex-col gap-3 border-b border-slate-200 p-4 sm:px-5">
          <div className="flex items-center gap-2">
            <h2 className="min-w-0 flex-1 text-lg font-semibold break-words">{stored ? <ServiceName service={stored}>{named(stored, language)}</ServiceName> : t.newService}</h2>
            <button type="button" className="button-quiet" aria-label={t.close} onClick={close}>✕</button>
          </div>
          <Segmented label={t.settings} value={tab} onChange={setTab}
            options={[['checks', tabName('checks')], ['look', tabName('look')], ['visitors', tabName('visitors')]]} />
        </div>

        <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4 sm:px-5">
          {tab === 'look' && (
            <>
              <div data-changed={changed('name') || changed('translations')} className="flex flex-col gap-1">
                <LocalizedInput t={t} label={t.serviceName} value={draft.name} translations={draft.translations} onChange={set} />
                {hint('name')}
                {hint('translations')}
              </div>
              {config.tags.length > 0 && (
                <fieldset data-changed={changed('tags')}>
                  <legend className="mb-1">{t.tabs.tags}</legend>
                  <div className="flex flex-wrap gap-2">
                    {config.tags.map((x) => (
                      <label key={x.id} className={choice}>
                        <input type="checkbox" className="sr-only" checked={!!draft.tags?.includes(x.id)} onChange={(e) => {
                          const next = e.target.checked ? [...(draft.tags ?? []), x.id].sort((a, b) => a - b) : draft.tags!.filter((id) => id !== x.id)
                          set({ tags: next.length ? next : undefined })
                        }} />
                        # {x.name}
                      </label>
                    ))}
                  </div>
                </fieldset>
              )}
              {field(t.group, 'group', (
                <select className="input" value={draft.group} onChange={(e) => set({ group: Number(e.target.value) })}>
                  <option value={0}>{t.noGroup}</option>
                  {config.groups.map((g) => <option key={g.id} value={g.id}>{g.name}</option>)}
                </select>
              ))}
              {stored && (
                <div className="grid items-start gap-3 sm:grid-cols-2">
                  {([['service', t.art.logo, stored.logo], ['serviceDark', t.art.logoDark, stored.logoDark]] as const).map(([prefix, label, version]) => (
                    <ImageField key={prefix} language={language} kind={`${prefix}-${stored.id}`} label={label} version={version} aspects={[1]} longest={512} onSaved={onChanged} />
                  ))}
                </div>
              )}
            </>
          )}

          {tab === 'checks' && (
            <>
              {draft.checks.length > 1 && (
                <div data-changed={changed('rule')} className="flex flex-col gap-1">
                  <span className="text-sm font-medium">{t.rule}</span>
                  <Segmented label={t.rule} value={draft.rule} options={[['all', t.ruleAll], ['any', t.ruleAny]]} onChange={(rule) => set({ rule })} />
                  {hint('rule')}
                </div>
              )}
              {draft.checks.map((c, i) => {
                const fail = failing(c)
                const look = config.statuses.find((s) => s.builtin === (fail ? 'down' : 'up'))
                const color = fail ? look?.color : undefined
                return (
                <section key={c.id ?? `new-${i}`} className="min-w-0 flex-none rounded-xl border border-slate-200"
                  style={color ? { borderColor: `${color}99`, backgroundImage: `linear-gradient(100deg, ${color}2e, ${color}0a)` } : undefined}>
                  <button type="button" className="flex w-full cursor-pointer items-center gap-2 p-3 text-left" aria-expanded={shown === i}
                    onClick={() => setShown(shown === i ? -1 : i)}>
                    <ChevronIcon open={shown === i} />
                    <span className="font-semibold uppercase">{c.type}</span>
                    <span className="min-w-0 flex-1 truncate font-mono text-sm">{c.target}</span>
                    {!!service.id && (!before(c) || !same(c, before(c))) && (
                      <span className="rounded-full bg-accent px-2 py-0.5 text-xs text-on-accent">{before(c) ? t.edits.changed : t.edits.added}</span>
                    )}
                    {c.internal && <span className="rounded-full bg-slate-500/15 px-2 py-0.5 text-xs">{t.visibility.internal}</span>}
                    {fail === undefined ? <span className="text-sm text-slate-500">{t.noResult}</span> : (
                      <span className="flex-none text-sm">
                        <StatusBadge status={look && { ...look, name: fail ? 'Fail' : 'OK', translations: undefined }} language={language} />
                      </span>
                    )}
                  </button>
                  {shown === i && (
                    <div className="flex min-w-0 flex-col gap-3 border-t border-slate-200 p-3">
                      <CheckFields language={language} check={c} at={`checks.${i}`} statuses={config.statuses} agents={agents}
                        seen={live.find((s) => s.id === c.id)} refused={error?.field ?? ''} field={field} hint={hint} changed={changed}
                        set={(change) => setCheck(i, change)} setOverride={(status, change) => setOverride(i, status, change)} />
                      <button type="button" className="button-remove self-start" onClick={() => { setShown(-1); set({ checks: draft.checks.filter((_, j) => j !== i) }) }}>{t.removeCheck}</button>
                    </div>
                  )}
                </section>
                )
              })}
              {removed > 0 && <p className="text-sm text-red-700">{t.edits.removed}: {removed}</p>}
              {hint('checks')}
              <button type="button" className="button-quiet self-start"
                onClick={() => { setShown(draft.checks.length); set({ checks: [...draft.checks, newCheck(agents[0]?.Name)] }) }}>{t.addCheck}</button>
            </>
          )}

          {tab === 'visitors' && (
            <>
              <div data-changed={changed('view')} className="flex flex-col gap-1">
                <span className="text-sm font-medium">{t.history.view}</span>
                <Segmented label={t.history.view} value={draft.view} options={[['history', t.history.viewHistory], ['status', t.history.viewStatus]]} onChange={(view) => set({ view })} />
                {hint('view')}
              </div>
              {draft.checks.length > 0 && (
                <fieldset className="flex flex-col gap-2">
                  <legend className="mb-1 text-sm font-medium">{t.visibility.hiddenChecks}</legend>
                  {draft.checks.map((c, i) => (
                    <label key={c.id ?? `new-${i}`} data-changed={changed(`checks.${i}.internal`)} className="flex items-center gap-2 text-sm">
                      <input type="checkbox" checked={!!c.internal} onChange={(e) => setCheck(i, { internal: e.target.checked })} />
                      <span className="font-semibold uppercase">{c.type}</span>
                      <span className="min-w-0 font-mono break-all">{c.target}</span>
                    </label>
                  ))}
                  {hint('internal')}
                </fieldset>
              )}
              <div className="flex flex-col items-start gap-1 text-sm">
                <span className="font-medium">{t.visibility.hiddenStatuses}</span>
                {hidden.length ? hidden.map((s) => <StatusBadge key={s.id} status={s} language={language} />) : <span className="text-slate-500">{t.visibility.none}</span>}
                <Link className="underline" to="/admin/statuses" onClick={close}>{t.visibility.change}</Link>
              </div>
            </>
          )}
        </div>

        <div className="flex flex-col gap-2 border-t border-slate-200 p-4 sm:px-5">
          {error && <p role="alert" className="text-red-700">{t.errors[error.code]}</p>}
          <div className="flex flex-wrap items-center justify-end gap-2 [&_button]:px-5 [&_button]:py-2 [&_button]:text-base [&_button]:font-medium">
            {draft.id !== 0 && (
              <span className="mr-auto">
                <ConfirmButton t={t} label={t.remove} question={t.removeService} onYes={() => void send(() => request('DELETE', `/api/services/${draft.id}`))} />
              </span>
            )}
            <button type="button" className="button-quiet" onClick={close}>{t.cancel}</button>
            {dirty && <button className="button" disabled={busy}>{t.save}</button>}
          </div>
        </div>
      </form>
    </dialog>
  )
}
