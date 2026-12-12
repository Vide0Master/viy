import { IconArrowLeft, IconEyeOff, IconHash, IconInfoCircle, IconPencil, IconPhoto, IconTrash } from '@tabler/icons-react'
import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { Link, Navigate, useNavigate } from 'react-router'
import {
  ApiError, errorCode, request, type Agent, type Check, type Config, type ErrorCode, type LiveState, type Override, type Service, type ServiceHistory,
} from './api'
import { Chart, SpanPicker, type Span } from './Chart'
import { CheckFields, placeholders } from './CheckFields'
import { Segmented, Button, Select } from './Controls'
import { DayBars } from './DayBars'
import { CheckLog } from './CheckLog'
import { every, usePolled } from './History'
import { ChevronIcon } from './Icons'
import { ConfirmButton } from './Groups'
import { languages, type Language } from './i18n'
import { ImageField } from './ImageField'
import { CheckChips, Panel } from './Layout'
import { EditableText, type Text } from './EditableText'
import { countChanges, named, same } from './rules'
import { Logo, ServiceGlow } from './ServiceArt'
import { StatusBadge } from './StatusBadge'
import { choice } from './Window'

export const newCheck = (agent = ''): Check =>
  ({ type: 'http', target: '', agent, interval: 30, timeout: 5, expectCode: 0, skipVerify: false, expect: '', record: 'A', resolver: '' })

type Props = {
  id: string // a number, or "new"
  language: Language
  config: Config
  agents: Agent[]
  live: LiveState
  reload: () => Promise<void>
  onSessionLost: () => void
}

/** One service for the administrator: its checks as editable cards with their graphs, and the settings of the service itself. */
export function ServiceEditor(props: Props) {
  const [span, setSpan] = useState<Span>('24h')
  // A service that does not exist yet has no history to ask for.
  return props.id === 'new' ? <Editor {...props} span={span} setSpan={setSpan} /> : <WithHistory {...props} span={span} setSpan={setSpan} />
}

type Inner = Props & { span: Span; setSpan: (s: Span) => void }

function WithHistory(props: Inner) {
  const { data } = usePolled<ServiceHistory>(`/api/services/${encodeURIComponent(props.id)}/history?range=${props.span}`, every(props.span), props.onSessionLost, true)
  return <Editor {...props} history={data} />
}

function Editor({ id, language, config, agents, live, reload, onSessionLost, span, setSpan, history }: Inner & { history?: ServiceHistory }) {
  const t = languages[language]
  const navigate = useNavigate()
  const isNew = id === 'new'
  const found = config.services.find((s) => String(s.id) === id)
  const [blank] = useState<Service>(() => ({ id: 0, name: '', group: 0, rule: 'all', view: 'history', checks: [newCheck(agents[0]?.Name)] }))
  const stored = found ?? blank
  // What is changed and not yet saved; everything else is as stored. The name and the logos are saved on their own.
  const [edits, setEdits] = useState<Partial<Pick<Service, 'checks' | 'view' | 'rule' | 'tags' | 'group' | 'name' | 'translations'>>>({})
  const draft = useMemo<Service>(() => ({ ...stored, ...edits }), [stored, edits])
  const [error, setError] = useState<{ code: ErrorCode; field: string }>()
  const [busy, setBusy] = useState(false)
  const [shown, setShown] = useState(-1) // the check whose details are open
  const [logged, setLogged] = useState(false) // every check shown as a log instead of a graph
  const [picking, setPicking] = useState(false)
  const count = isNew ? 1 : countChanges(stored, draft)

  useEffect(() => {
    if (!count) return
    const warn = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [count])

  if (!isNew && !found) return <Navigate to="/admin/services" replace />

  const set = (change: typeof edits) => {
    setError(undefined)
    setEdits((e) => ({ ...e, ...change }))
  }
  const setCheck = (i: number, change: Partial<Check>) => set({ checks: draft.checks.map((c, j) => (j === i ? { ...c, ...change } : c)) })
  function setOverride(i: number, status: number, change: Override) {
    const own: Record<string, Override> = draft.checks[i].overrides ?? {}
    const next: Override = { ...own[status], ...change }
    const overrides: Record<string, Override> = { ...own, [status]: next }
    if (!next.count && !next.ms && !next.codes && !next.days) delete overrides[status]
    setCheck(i, { overrides })
  }

  async function run(action: () => Promise<void>) {
    setBusy(true)
    setError(undefined)
    try {
      await action()
    } catch (err) {
      const field = err instanceof ApiError ? err.field : ''
      setError({ code: errorCode(err), field })
      if (field.startsWith('checks.')) setShown(Number(field.split('.')[1]))
    } finally {
      setBusy(false)
    }
  }

  const save = () => run(async () => {
    if (isNew) {
      const made = await request<Service>('POST', '/api/services', draft)
      await reload()
      navigate(`/admin/services/${made.id}`, { replace: true })
      return
    }
    await request('PUT', `/api/services/${draft.id}`, draft)
    await reload()
    setEdits({})
  })
  const rename = async (text: Text) => {
    await request('PUT', `/api/services/${stored.id}`, { ...stored, name: text.name, translations: text.translations })
    await reload()
  }

  const before = (c: Check) => stored.checks.find((o) => c.id && o.id === c.id)
  // Whether a value, named as the server names it, differs from what is saved. A new service has nothing saved.
  const changed = (name: string): true | undefined => {
    const [first, i, key] = name.split('.')
    if (isNew) return undefined
    if (first !== 'checks') return !same(draft[first as keyof Service], stored[first as keyof Service]) || undefined
    const check = draft.checks[Number(i)]
    const old = before(check)
    return (!old || !same(check[key as keyof Check], old[key as keyof Check])) || undefined
  }
  const hint = (field: string) => {
    if (error?.field !== field) return null
    const last = field.split('.').pop() as keyof typeof t.fields
    return <span role="alert" className="text-sm text-red-700">{t.fields[last] ?? t.fields.other}</span>
  }
  const field = (label: string, name: string, control: ReactNode) => (
    <label data-changed={changed(name)} className="flex min-w-0 flex-col gap-1">
      <span className="text-sm font-medium">{label}</span>
      {control}
      {hint(name)}
    </label>
  )

  const state = live.services.find((s) => s.id === stored.id)
  const status = config.statuses.find((x) => x.id === state?.full) ?? config.statuses.find((x) => x.builtin === 'nodata')
  const hiddenStatuses = config.statuses.filter((s) => s.internal)
  const removed = stored.checks.filter((o) => o.id && !draft.checks.some((c) => c.id === o.id)).length
  const noLogo = !stored.logo && !stored.logoDark

  return (
    <div className="flex flex-col gap-4">
      <Button className="self-start" to="/admin/services"
        onClick={(e) => { if (count && !window.confirm(t.unsaved)) e.preventDefault() }}>
        <IconArrowLeft aria-hidden="true" className="size-4" />{t.history.backToServices}
      </Button>

      <div className="card arted relative flex flex-wrap items-center gap-3 p-4">
        {!isNew && <ServiceGlow service={stored} />}
        {!isNew && (
          <button type="button" className="group relative flex size-10 shrink-0 cursor-pointer items-center justify-center overflow-hidden rounded-xl text-slate-500 ring-1 ring-slate-300 ring-dashed data-[set]:ring-0"
            data-set={noLogo ? undefined : ''} aria-label={noLogo ? t.logoAdd : t.logoChange} title={noLogo ? t.logoAdd : t.logoChange} onClick={() => setPicking(true)}>
            {noLogo ? <IconPhoto aria-hidden="true" className="size-5" /> : <Logo service={stored} className="size-10 object-contain" />}
            {!noLogo && (
              <span className="absolute inset-0 flex items-center justify-center bg-slate-900/55 text-white opacity-0 transition group-hover:opacity-100 group-focus-visible:opacity-100">
                <IconPencil aria-hidden="true" className="size-5" />
              </span>
            )}
          </button>
        )}
        <h1 className="min-w-0 flex-1 text-xl font-semibold">
          {isNew
            ? <EditableText always translated t={t} label={t.serviceName} value={draft.name} translations={draft.translations} onChange={set} />
            : <EditableText translated t={t} label={t.renameService} value={stored.name} translations={stored.translations} shown={named(stored, language)} onSave={rename} />}
          {hint('name')}
          {hint('translations')}
        </h1>
        {!isNew && <StatusBadge status={status} language={language} />}
        {history && <div className="basis-full"><DayBars language={language} statuses={history.statuses} days={history.days} uptime={history.uptime} /></div>}
      </div>
      {error && !error.field && <p role="alert" className="text-red-700">{t.errors[error.code]}</p>}

      <div className="flex flex-wrap items-end gap-x-6 gap-y-3">
        <div data-changed={changed('view')} className="flex flex-col gap-1">
          <span className="text-sm font-medium">{t.history.view}</span>
          <Segmented label={t.history.view} value={draft.view} options={[['history', t.history.viewHistory], ['days', t.history.viewDays], ['status', t.history.viewStatus]]} onChange={(view) => set({ view })} />
          {hint('view')}
        </div>
        {draft.checks.length > 1 && (
          <div data-changed={changed('rule')} className="flex flex-col gap-1">
            <span className="text-sm font-medium">{t.rule}</span>
            <Segmented label={t.rule} value={draft.rule} options={[['all', t.ruleAll], ['any', t.ruleAny]]} onChange={(rule) => set({ rule })} />
            {hint('rule')}
          </div>
        )}
      </div>

      {history && (
        <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
          <Segmented label={`${t.history.graph} / ${t.history.log}`} value={logged ? 'log' : 'graph'}
            options={[['graph', t.history.graph], ['log', t.history.log]]} onChange={(v) => setLogged(v === 'log')} />
          {/* The period belongs to the graphs. */}
          {!logged && <SpanPicker t={t} value={span} onChange={setSpan} />}
        </div>
      )}

      {draft.checks.map((c, i) => {
        const result = state?.checks.find((s) => s.id === c.id)
        // A card says only whether its check works; warnings such as slowness are not failures.
        const fail = result?.last ? !result.last.ok || config.statuses.find((s) => s.id === result.status)?.effect === 'outage' : undefined
        const look = config.statuses.find((s) => s.builtin === (fail ? 'down' : 'up'))
        const at = `checks.${i}`
        const points = history?.checks.find((h) => c.id && h.id === c.id)?.points
        const names = agents.find((a) => a.Name === c.agent)?.Containers ?? []
        return (
          <section key={c.id ?? `new-${i}`} className="card flex min-w-0 flex-col gap-3 overflow-hidden p-4">
            <div className="flex flex-wrap items-stretch gap-x-3">
              <CheckChips corner="-mt-4 -ml-4" type={c.type} target={c.target} agent={c.agent}
                edit={{
                  agents: agents.map((a) => a.Name), containers: names, noAgent: t.noAgent, placeholder: placeholders[c.type],
                  labels: { type: t.type, target: t.target, agent: t.agent },
                  changed: { type: !!changed(`${at}.type`), target: !!changed(`${at}.target`), agent: !!changed(`${at}.agent`) },
                  onType: (type) => setCheck(i, { type: type as Check['type'], record: c.record || 'A' }),
                  onTarget: (target) => setCheck(i, { target }),
                  onAgent: (agent) => setCheck(i, { agent }),
                }} />
              {fail !== undefined && <span className="-mt-4 ml-auto flex items-center"><StatusBadge status={look && { ...look, name: fail ? 'Fail' : 'OK', translations: undefined }} language={language} /></span>}
            </div>
            {(c.type === 'docker' || c.type === 'ping') && <span className="text-sm text-slate-500">{c.type === 'docker' ? t.dockerHint : t.pingHint}</span>}
            {hint(`${at}.type`)}{hint(`${at}.target`)}{hint(`${at}.agent`)}
            {/* The graph keeps its place under the log, so that the page does not move when they swap. */}
            <div className="relative min-h-48">
              <div className={c.id && logged ? 'invisible' : ''}>
                {points && <Chart bare table={false} t={t} locale={language} points={points} span={span} unit={t.ms} label={`${c.type.toUpperCase()} ${c.target}`} />}
              </div>
              {c.id && logged && <CheckLog id={c.id} language={language} onLost={onSessionLost} />}
            </div>
            <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
              <label data-changed={changed(`${at}.internal`)} className="flex cursor-pointer items-center gap-1.5 text-sm">
                <input type="checkbox" checked={!!c.internal} onChange={(e) => setCheck(i, { internal: e.target.checked })} />
                <IconEyeOff aria-hidden="true" className="size-4" />{t.visibility.hideShort}
              </label>
              <span className="group relative flex items-center">
                <button type="button" className="text-slate-500 hover:text-slate-800 dark:hover:text-slate-200" aria-label={t.visibility.hideInfo}><IconInfoCircle aria-hidden="true" className="size-4" /></button>
                <span role="tooltip" className="pointer-events-none absolute bottom-full left-0 z-20 mb-2 w-60 rounded-lg bg-card p-2 text-xs opacity-0 shadow-lg ring-1 ring-slate-500/30 transition group-focus-within:opacity-100 group-hover:opacity-100">{t.visibility.hideInfo}</span>
              </span>
              <Button className="whitespace-nowrap" type="button" aria-expanded={shown === i} onClick={() => setShown(shown === i ? -1 : i)}>
                {t.details}<ChevronIcon open={shown === i} />
              </Button>
              <Button variant="remove" className="ml-auto" type="button" aria-label={t.removeCheck} title={t.removeCheck}
                onClick={() => { setShown(-1); set({ checks: draft.checks.filter((_, j) => j !== i) }) }}><IconTrash aria-hidden="true" className="size-4" /></Button>
            </div>
            {shown === i && (
              <div className="flex min-w-0 flex-col gap-3 border-t border-slate-200 pt-3">
                <CheckFields language={language} check={c} at={at} statuses={config.statuses} seen={result}
                  refused={error?.field ?? ''} field={field} hint={hint} changed={changed}
                  set={(change) => setCheck(i, change)} setOverride={(status, change) => setOverride(i, status, change)} />
              </div>
            )}
          </section>
        )
      })}
      {draft.checks.length === 0 && <p className="text-slate-500">{t.checksTab.none}</p>}
      {hint('checks')}
      {removed > 0 && <p className="text-sm text-red-700">{t.edits.removed}: {removed}</p>}
      <Button className="self-start" type="button" 
        onClick={() => { setShown(draft.checks.length); set({ checks: [...draft.checks, newCheck(agents[0]?.Name)] }) }}>{t.addCheck}</Button>

      <Panel title={t.settings}>
        {(config.tags.length > 0) && (
          <fieldset data-changed={changed('tags')}>
            <legend className="mb-1">{t.tabs.tags}</legend>
            <div className="flex flex-wrap gap-2">
              {config.tags.map((x) => (
                <label key={x.id} className={choice}>
                  <input type="checkbox" className="sr-only" checked={!!draft.tags?.includes(x.id)} onChange={(e) => {
                    const next = e.target.checked ? [...(draft.tags ?? []), x.id].sort((a, b) => a - b) : draft.tags!.filter((tag) => tag !== x.id)
                    set({ tags: next.length ? next : undefined })
                  }} />
                  <IconHash aria-hidden="true" className="size-[1em]" />{x.name}
                </label>
              ))}
            </div>
          </fieldset>
        )}
        {field(t.group, 'group', (
          <Select className="w-full" value={draft.group} onChange={(e) => set({ group: Number(e.target.value) })}>
            <option value={0}>{t.noGroup}</option>
            {config.groups.map((g) => <option key={g.id} value={g.id}>{g.name}</option>)}
          </Select>
        ))}
        {!isNew && (
          <div className="grid items-start gap-3 sm:grid-cols-2">
            {([['service', t.art.logo, stored.logo], ['serviceDark', t.art.logoDark, stored.logoDark]] as const).map(([prefix, label, version]) => (
              <ImageField key={prefix} language={language} kind={`${prefix}-${stored.id}`} label={label} version={version} aspects={[1]} longest={512} onSaved={reload} />
            ))}
          </div>
        )}
        {hint('internal')}
        <div className="flex flex-col items-start gap-1 text-sm">
          <span className="font-medium">{t.visibility.hiddenStatuses}</span>
          {hiddenStatuses.length ? hiddenStatuses.map((s) => <StatusBadge key={s.id} status={s} language={language} />) : <span className="text-slate-500">{t.visibility.none}</span>}
          <Link className="underline" to="/admin/statuses">{t.visibility.change}</Link>
        </div>
        {!isNew && (
          <div className="flex flex-wrap">
            <ConfirmButton t={t} label={t.remove} question={t.removeService}
              onYes={() => void run(async () => { await request('DELETE', `/api/services/${stored.id}`); await reload(); navigate('/admin/services', { replace: true }) })} />
          </div>
        )}
      </Panel>

      {!isNew && <ImageField bare show={picking} onHide={() => setPicking(false)} language={language} kind={`service-${stored.id}`} label={t.art.logo} aspects={[1]} longest={512} onSaved={reload} />}

      {count > 0 && (
        <div role="region" aria-label={t.save} className="glass sticky bottom-3 z-10 flex flex-wrap items-center gap-3 rounded-2xl px-4 py-3">
          <span className={`min-w-0 flex-1 text-sm ${error ? 'text-red-700' : ''}`}>{error ? t.errors[error.code] : isNew ? t.newService : t.unsavedCount.replace('{n}', String(count))}</span>
          {!isNew && <Button type="button" disabled={busy} onClick={() => { setEdits({}); setError(undefined); setShown(-1) }}>{t.cancel}</Button>}
          <Button variant="primary" type="button" disabled={busy} onClick={() => void save()}>{t.save}</Button>
        </div>
      )}
    </div>
  )
}
