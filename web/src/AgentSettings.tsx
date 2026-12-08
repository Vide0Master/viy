import { NumberField } from './Controls'
import { useCallback, useState, type FormEvent } from 'react'
import { ApiError, errorCode, request, type Agent, type AgentSettings, type AgentSettingsView, type ErrorCode } from './api'
import { usePolled } from './History'
import type { Strings } from './i18n'
import { pending, words } from './rules'

/** What one agent runs with, and what the administrator tells it to. */
export function AgentSettingsPanel({ t, name }: { t: Strings; name: string }) {
  const path = `/api/agents/${encodeURIComponent(name)}/settings`
  // After a save the state is asked again at once, not at the next turn.
  const [round, setRound] = useState(0)
  const { data, error } = usePolled<AgentSettingsView>(`${path}?r=${round}`, 3)
  const [held, setHeld] = useState<AgentSettingsView>()
  if (data && data !== held) setHeld(data)
  const view = data ?? held
  const again = useCallback(() => setRound((n) => n + 1), [])
  const a = t.agentSettings
  if (!view) return <p role={error ? 'alert' : undefined} className="basis-full text-sm">{error ? t.errors[error] : t.loading}</p>
  const start = view.dictated ?? view.reported
  return (
    <div className="flex basis-full flex-col gap-2 border-t border-slate-200 pt-3 text-sm">
      <Address t={t} name={name} />
      {!start && <p className="text-slate-500">{a.unknown}</p>}
      {view.error && <p role="alert" className="break-words text-red-700">{a.agentError}: {view.error}</p>}
      {start && (
        <>
          <p className="text-slate-500">{view.dictated ? a.dictated : a.own}</p>
          {view.dictated && pending(view.dictated, view.reported) && <p className="text-orange-700">{a.pending}</p>}
          <Form t={t} path={path} start={start} dictated={!!view.dictated} onChanged={again} />
        </>
      )}
    </div>
  )
}

/** Where the agent connects from, and whether its key works from anywhere else. */
function Address({ t, name }: { t: Strings; name: string }) {
  const [round, setRound] = useState(0)
  const found = usePolled<Agent[]>(`/api/agents?r=${round}`, 5).data?.find((x) => x.Name === name)
  const [held, setHeld] = useState<Agent>()
  if (found && found !== held) setHeld(found)
  const [error, setError] = useState<ErrorCode>()
  const address = held?.Bound || held?.IP
  if (!address) return null

  async function bind(value: string) {
    setError(undefined)
    try {
      await request('PUT', `/api/agents/${encodeURIComponent(name)}/address`, { address: value })
      setRound((n) => n + 1)
    } catch (err) {
      setError(errorCode(err))
    }
  }

  return (
    <div className="flex flex-col gap-1">
      {held!.IP && <p className="break-all">{t.address.from} <code>{held!.IP}</code></p>}
      <label className="flex items-center gap-2">
        <input type="checkbox" checked={!!held!.Bound} onChange={(e) => void bind(e.target.checked ? held!.IP : '')} />
        <span className="break-all">{t.address.only} <code>{address}</code></span>
      </label>
      <span className="text-slate-500">{t.address.hint}</span>
      {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}
    </div>
  )
}

// The fields keep what was typed while the state above is polled.
function Form({ t, path, start, dictated, onChanged }: { t: Strings; path: string; start: AgentSettings; dictated: boolean; onChanged: () => void }) {
  const a = t.agentSettings
  const [values, setValues] = useState(start)
  const [exclude, setExclude] = useState(start.dockerExclude.join('\n'))
  const [error, setError] = useState<string>()
  const [saved, setSaved] = useState(false)
  const [was, setWas] = useState(dictated)
  if (was !== dictated) {
    setWas(dictated)
    if (!dictated) {
      setValues(start)
      setExclude(start.dockerExclude.join('\n'))
      setSaved(false)
    }
  }
  const change = (next: Partial<AgentSettings>) => {
    setSaved(false)
    setValues((v) => ({ ...v, ...next }))
  }

  async function send(method: 'PUT' | 'DELETE', body?: AgentSettings) {
    setError(undefined)
    try {
      await request(method, path, body)
      setSaved(method === 'PUT')
      onChanged()
    } catch (err) {
      const field = err instanceof ApiError && err.code === 'invalid' ? err.field : ''
      setError(field ? `${t.errors.invalid}: ${(a.fields as Record<string, string>)[field] ?? t.fields.other}` : t.errors[errorCode(err)])
    }
  }

  function submit(e: FormEvent) {
    e.preventDefault()
    void send('PUT', { ...values, dockerExclude: words(exclude) })
  }

  const text = (key: 'server' | 'fingerprint', label: string, hint: string) => (
    <label className="flex flex-col gap-1">
      {label}
      <input className="input" value={values[key]} onChange={(e) => change({ [key]: e.target.value })} />
      <span className="text-slate-500">{hint}</span>
    </label>
  )
  const tick = (key: 'host' | 'checks' | 'docker', label: string) => (
    <label className="flex items-center gap-2">
      <input type="checkbox" checked={values[key]} onChange={(e) => change({ [key]: e.target.checked })} />
      {label}
    </label>
  )

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-3">
      {text('server', a.server, a.addressHint)}
      {text('fingerprint', a.fingerprint, a.fingerprintHint)}
      <label className="flex flex-col gap-1">
        {a.interval}
        <NumberField min={1} max={3600} value={values.interval || ''} onChange={(e) => change({ interval: Number(e.target.value) })} />
      </label>
      {tick('host', a.host)}
      {tick('checks', a.checks)}
      {tick('docker', a.docker)}
      {values.docker && (
        <>
          <p className="text-slate-500">{a.dockerHint}</p>
          <label className="flex flex-col gap-1">
            {a.exclude}
            <textarea className="input" rows={3} value={exclude} onChange={(e) => { setSaved(false); setExclude(e.target.value) }} />
            <span className="text-slate-500">{a.excludeHint}</span>
          </label>
        </>
      )}
      {error && <p role="alert" className="text-red-700">{error}</p>}
      <div className="flex flex-wrap gap-2">
        <button className="button">{saved ? a.saved : t.save}</button>
        {dictated && <button type="button" className="button-quiet" onClick={() => void send('DELETE')}>{a.release}</button>}
      </div>
    </form>
  )
}
