import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { AgentSettingsPanel } from './AgentSettings'
import { NumberField, Segmented, Button, IconButton } from './Controls'
import { Panel, Tab } from './Layout'
import { GearIcon } from './Icons'
import { EditableText } from './EditableText'
import { errorCode, request, type Agent, type ErrorCode, type Service } from './api'
import type { Strings } from './i18n'
import { differs, envOf } from './rules'
import { tag } from './clock'

type Props = { t: Strings; locale: string; version: string; agents: Agent[]; services: Service[]; onChanged: () => void }

export function Agents({ t, locale, version, agents, services, onChanged }: Props) {
  const checksOf = (name: string) => services.flatMap((s) => s.checks).filter((c) => c.agent === name).length
  const [created, setCreated] = useState<{ name: string; config: string }>()
  const [revoking, setRevoking] = useState<string>()
  const [open, setOpen] = useState<string>()
  const [error, setError] = useState<ErrorCode>()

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
      onChanged()
      if (created?.name === name) setCreated(undefined)
    })
  }

  return (
    <Tab title={t.agents}>
      {agents.length === 0 && <p className="text-slate-500">{t.noAgents}</p>}

      {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}

      {agents.length > 0 && (
        <ul className="card divide-y divide-slate-200">
          {agents.map((a) => (
            <li key={a.Name} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3">
              <div className="min-w-0 flex-1 basis-full sm:basis-0">
                <EditableText t={t} label={`${t.renameAgent}: ${a.Name}`} value={a.Name} maxLength={64} pattern={/^[A-Za-z0-9._-]+$/}
                  className="font-medium break-all"
                  shown={<Link className="hover:underline" to={`/admin/agents/${encodeURIComponent(a.Name)}`}>{a.Name}</Link>}
                  onSave={async ({ name }) => { await request('PUT', `/api/agents/${encodeURIComponent(a.Name)}/name`, { name }); onChanged() }} />
                <div className="text-sm text-slate-500">
                  {a.LastSeen.startsWith('0001')
                    ? t.never
                    : `${a.Hostname} · ${a.OS}${a.IP && ` · ${a.IP}`} · ${t.lastSeen}: ${new Date(a.LastSeen).toLocaleString(tag(locale))}`}
                </div>
                {a.Version && (
                  <div className="text-sm break-all text-slate-500">
                    Viy {a.Version}
                    {version && differs(a.Version, version) && <span className="text-orange-700"> · {t.versions.differs}</span>}
                  </div>
                )}
              </div>
              <span className={a.Online ? 'text-green-700' : 'text-orange-700'}>{a.Online ? t.online : t.offline}</span>
              {!a.BlockedUntil.startsWith('0001') && <span className="text-sm text-red-700">{t.address.blocked} {new Date(a.BlockedUntil).toLocaleTimeString(tag(locale))}</span>}
              {revoking === a.Name ? (
                <span className="flex basis-full flex-wrap items-center justify-end gap-2">
                  <span className="text-sm">
                      {t.revokeAsk}
                      {checksOf(a.Name) > 0 && ` ${t.revokeChecks}: ${checksOf(a.Name)}.`}
                    </span>
                  <Button variant="danger" onClick={() => revoke(a.Name)}>{t.revokeYes}</Button>
                  <Button onClick={() => setRevoking(undefined)}>{t.cancel}</Button>
                </span>
              ) : (
                <span className="flex gap-1">
                  <IconButton look="fill" aria-expanded={open === a.Name} label={`${t.settings}: ${a.Name}`} icon={<GearIcon />} onClick={() => setOpen(open === a.Name ? undefined : a.Name)} />
                  <Button onClick={() => setRevoking(a.Name)}>{t.revoke}</Button>
                </span>
              )}
              {open === a.Name && <AgentSettingsPanel t={t} name={a.Name} />}
            </li>
          ))}
        </ul>
      )}

      {created ? (
        <NewKey t={t} name={created.name} config={created.config} onClose={() => setCreated(undefined)} />
      ) : (
        <Panel title={t.addAgent} hint={t.nameHint}>
          <form onSubmit={add} className="flex flex-wrap gap-2">
            <input id="agent-name" name="name" aria-label={t.agentName} className="input min-w-0 flex-1" required maxLength={64} pattern="[A-Za-z0-9._\-]+" />
            <Button variant="primary">{t.addAgent}</Button>
          </form>
        </Panel>
      )}
    </Tab>
  )
}

type Connection = { address: string; inner: number; port: number }

/** The port agents are told, where a port forward makes it differ from the one listened on. */
export function ConnectionSection({ t }: { t: Strings }) {
  const [connection, setConnection] = useState<Connection>()
  const [port, setPort] = useState('')
  const [saved, setSaved] = useState(false)
  const [error, setError] = useState<ErrorCode>()
  const load = useCallback(() => request<Connection>('GET', '/api/connection').then((c) => {
    setConnection(c)
    setPort(c.port ? String(c.port) : '')
  }).catch((err) => setError(errorCode(err))), [])
  useEffect(() => void load(), [load])

  async function save(e: FormEvent) {
    e.preventDefault()
    setError(undefined)
    try {
      await request('PUT', '/api/connection', { port: Number(port) })
      setSaved(true)
      await load()
    } catch (err) {
      setError(errorCode(err))
    }
  }

  return (
    <section className="flex flex-col gap-3">
      <h3 className="text-base font-semibold">{t.connection.title}</h3>
      {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}
      {connection && (
        <>
          <form onSubmit={save} noValidate className="flex flex-wrap items-end gap-3">
            <label className="flex flex-col gap-1 text-sm">
              {t.connection.port}
              <NumberField min={1} max={65535} placeholder={String(connection.inner)} value={port} onChange={(e) => { setPort(e.target.value); setSaved(false) }} />
            </label>
            <Button variant="primary">{saved ? t.history.saved : t.save}</Button>
          </form>
          <p className="text-sm break-all">{t.connection.address}: <code>{connection.address}</code></p>
          <p className="text-sm text-slate-500">{t.connection.hint}</p>
        </>
      )}
    </section>
  )
}

function NewKey({ t, name, config, onClose }: { t: Strings; name: string; config: string; onClose: () => void }) {
  const block = useRef<HTMLPreElement>(null)
  const [copy, setCopy] = useState<'copied' | 'selectToCopy'>()
  const [format, setFormat] = useState<'env' | 'yaml'>('env')
  const text = format === 'env' ? envOf(config) : config

  async function copyConfig() {
    try {
      await navigator.clipboard.writeText(text)
      setCopy('copied')
    } catch {
      // No clipboard on plain HTTP outside localhost: select the text instead.
      getSelection()?.selectAllChildren(block.current!)
      setCopy('selectToCopy')
    }
  }

  return (
    <section className="rounded-xl border border-orange-300 bg-orange-50 p-4">
      <h2 className="font-semibold break-all">{name}</h2>
      <div className="my-2">
        <Segmented label={t.configFormat} value={format} options={[['env', '.env'], ['yaml', 'YAML']]} onChange={(v) => { setFormat(v); setCopy(undefined) }} />
      </div>
      <p>{t.configTitle[format]}</p>
      <pre ref={block} className="my-3 overflow-x-auto rounded-lg bg-slate-900 p-3 text-sm text-white">{text}</pre>
      <p className="mb-3 text-sm font-medium text-orange-800">{t.configWarning}</p>
      <div className="flex gap-2">
        <Button variant="primary" onClick={copyConfig}>{copy ? t[copy] : t.copy}</Button>
        <Button onClick={onClose}>{t.close}</Button>
      </div>
    </section>
  )
}
