import { useEffect, useRef, useState, type FormEvent } from 'react'
import { errorCode, request, type Agent, type ErrorCode } from './api'
import type { Strings } from './i18n'

type Props = { t: Strings; locale: string; onSessionLost: () => void }

export function Agents({ t, locale, onSessionLost }: Props) {
  const [agents, setAgents] = useState<Agent[]>()
  const [created, setCreated] = useState<{ name: string; config: string }>()
  const [revoking, setRevoking] = useState<string>()
  const [error, setError] = useState<ErrorCode>()

  useEffect(() => {
    const stream = new EventSource('/api/stream')
    stream.addEventListener('agents', (e) => {
      setAgents(JSON.parse(e.data))
      setError((current) => (current === 'network' ? undefined : current))
    })
    // A broken stream means either a lost session or an unreachable aggregator.
    let reload: number | undefined
    stream.onerror = () => {
      request<{ loggedIn: boolean }>('GET', '/api/state')
        .then((s) => !s.loggedIn && onSessionLost())
        .catch(() => setError('network'))
      // The browser stops retrying after an HTTP error; reload the list when the server is back.
      if (stream.readyState === EventSource.CLOSED) reload = window.setTimeout(onSessionLost, 3000)
    }
    return () => {
      clearTimeout(reload)
      stream.close()
    }
  }, [onSessionLost])

  async function act(action: () => Promise<void>) {
    setError(undefined)
    try {
      await action()
    } catch (err) {
      setError(errorCode(err))
    }
  }

  function add(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = e.currentTarget
    const name = String(new FormData(form).get('name'))
    void act(async () => {
      setCreated(await request('POST', '/api/agents', { name }))
      form.reset()
    })
  }

  function revoke(name: string) {
    void act(async () => {
      await request('DELETE', `/api/agents/${encodeURIComponent(name)}`)
      setRevoking(undefined)
      setAgents((list) => list?.filter((a) => a.Name !== name))
      if (created?.name === name) setCreated(undefined)
    })
  }

  if (!agents) return <p>{error ? t.errors[error] : t.loading}</p>
  const offline = agents.filter((a) => !a.Online).length

  return (
    <div className="flex flex-col gap-6">
      <div className={`rounded-md px-5 py-3.5 text-lg font-semibold text-white ${agents.length === 0 ? 'bg-slate-500' : offline ? 'bg-orange-600' : 'bg-green-700'}`}>
        {agents.length === 0 ? t.noAgents : offline ? `${t.someOffline}: ${offline}` : t.allOnline}
      </div>

      {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}

      {agents.length > 0 && (
        <section>
          <h2 className="mb-2 text-lg font-semibold">{t.agents}</h2>
          <ul className="divide-y divide-slate-200 rounded-md border border-slate-200">
            {agents.map((a) => (
              <li key={a.Name} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3">
                <div className="min-w-0 flex-1 basis-full sm:basis-0">
                  <div className="font-medium break-all">{a.Name}</div>
                  <div className="text-sm text-slate-500">
                    {a.LastSeen.startsWith('0001')
                      ? t.never
                      : `${a.Hostname} · ${a.OS} · ${t.lastSeen}: ${new Date(a.LastSeen).toLocaleString(locale)}`}
                  </div>
                </div>
                <span className={a.Online ? 'text-green-700' : 'text-orange-700'}>{a.Online ? t.online : t.offline}</span>
                {revoking === a.Name ? (
                  <span className="flex basis-full flex-wrap items-center justify-end gap-2">
                    <span className="text-sm">{t.revokeAsk}</span>
                    <button className="button-danger" onClick={() => revoke(a.Name)}>{t.revokeYes}</button>
                    <button className="button-quiet" onClick={() => setRevoking(undefined)}>{t.cancel}</button>
                  </span>
                ) : (
                  <button className="button-quiet" onClick={() => setRevoking(a.Name)}>{t.revoke}</button>
                )}
              </li>
            ))}
          </ul>
        </section>
      )}

      {created ? (
        <NewKey t={t} name={created.name} config={created.config} onClose={() => setCreated(undefined)} />
      ) : (
        <form onSubmit={add} className="flex flex-col gap-1">
          <label htmlFor="agent-name" className="font-medium">{t.agentName}</label>
          <div className="flex flex-wrap gap-2">
            <input id="agent-name" name="name" className="input min-w-0 flex-1" required maxLength={64} pattern="[A-Za-z0-9._\-]+" />
            <button className="button">{t.addAgent}</button>
          </div>
          <span className="text-sm text-slate-500">{t.nameHint}</span>
        </form>
      )}
    </div>
  )
}

function NewKey({ t, name, config, onClose }: { t: Strings; name: string; config: string; onClose: () => void }) {
  const block = useRef<HTMLPreElement>(null)
  const [copy, setCopy] = useState<'copied' | 'selectToCopy'>()

  async function copyConfig() {
    try {
      await navigator.clipboard.writeText(config)
      setCopy('copied')
    } catch {
      // No clipboard on plain HTTP outside localhost: select the text instead.
      getSelection()?.selectAllChildren(block.current!)
      setCopy('selectToCopy')
    }
  }

  return (
    <section className="rounded-md border border-orange-300 bg-orange-50 p-4">
      <h2 className="font-semibold break-all">{name}</h2>
      <p>{t.configTitle}</p>
      <pre ref={block} className="my-3 overflow-x-auto rounded bg-slate-900 p-3 text-sm text-slate-100">{config}</pre>
      <p className="mb-3 text-sm font-medium text-orange-800">{t.configWarning}</p>
      <div className="flex gap-2">
        <button className="button" onClick={copyConfig}>{copy ? t[copy] : t.copy}</button>
        <button className="button-quiet" onClick={onClose}>{t.close}</button>
      </div>
    </section>
  )
}
