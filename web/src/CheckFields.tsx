import { useState, type ReactNode } from 'react'
import type { Agent, Check, CheckState, Override, Status } from './api'
import { NumberField } from './Controls'
import { languages, type Language } from './i18n'
import { daysLeft, memorySize } from './rules'
import { StatusBadge, statusName } from './StatusBadge'
import { tag } from './clock'

const placeholders = { http: 'https://example.com/health', tcp: 'example.com:5432', tls: 'example.com:465', dns: 'example.com', ping: 'example.com', docker: 'web' }
const records = ['A', 'AAAA', 'CNAME', 'MX', 'TXT', 'NS']

type Props = {
  language: Language
  check: Check
  at: string // the check's place, as the server names refused values
  statuses: Status[]
  agents: Agent[]
  seen?: CheckState
  refused: string
  set: (change: Partial<Check>) => void
  setOverride: (status: number, change: Override) => void
  field: (label: string, name: string, control: ReactNode) => ReactNode
  hint: (name: string) => ReactNode
  changed: (name: string) => true | undefined
}

/** The target of a Docker check: typed by hand, or picked from what the agent sees by a part of the name. */
function ContainerTarget({ value, names, placeholder, onChange }: { value: string; names: string[]; placeholder: string; onChange: (name: string) => void }) {
  const [open, setOpen] = useState(false)
  const found = names.filter((n) => n.toLowerCase().includes(value.trim().toLowerCase()) && n !== value)
  return (
    <>
      <input className="input font-mono text-sm" maxLength={2000} value={value} onChange={(e) => onChange(e.target.value)} placeholder={placeholder}
        autoComplete="off" onFocus={() => setOpen(true)} onBlur={() => setOpen(false)} />
      {open && found.length > 0 && (
        <ul className="card max-h-44 overflow-y-auto p-1 font-mono text-sm">
          {found.map((n) => (
            // mousedown, not click: the input loses focus first and would close the list.
            <li key={n}><button type="button" className="block w-full cursor-pointer rounded-lg px-2 py-1 text-left hover:bg-accent/15" onMouseDown={(e) => { e.preventDefault(); onChange(n); setOpen(false) }}>{n}</button></li>
          ))}
        </ul>
      )}
    </>
  )
}

export function CheckFields({ language, check: c, at, statuses, agents, seen, refused, set, setOverride, field, hint, changed }: Props) {
  const t = languages[language]
  const number = (value: number | undefined, change: (n: number) => void) => (
    <NumberField value={value || ''} onChange={(e) => change(Number(e.target.value))} />
  )
  return (
    <>
    {hint(`${at}.id`)}
    {field(t.type, `${at}.type`, (
      <select className="input" value={c.type} onChange={(e) => set({ type: e.target.value as Check['type'], record: c.record || 'A' })}>
        <option value="http">HTTP</option>
        <option value="tcp">TCP</option>
        <option value="tls">TLS</option>
        <option value="dns">DNS</option>
        <option value="ping">Ping (ICMP)</option>
        <option value="docker">Docker</option>
      </select>
    ))}
    {field(t.target, `${at}.target`, (
      <>
        {c.type === 'docker' && agents.find((a) => a.Name === c.agent)?.Containers?.length
          ? <ContainerTarget value={c.target} names={agents.find((a) => a.Name === c.agent)!.Containers!} placeholder={placeholders.docker} onChange={(target) => set({ target })} />
          : <input className="input font-mono text-sm" maxLength={2000} value={c.target} onChange={(e) => set({ target: e.target.value })}
            placeholder={placeholders[c.type]} />}
        <span className="text-sm text-slate-500">{c.type === 'docker' ? t.dockerHint : c.type === 'ping' ? t.pingHint : t.targetHint}</span>
      </>
    ))}
    {c.type === 'dns' && (
      <>
        {field(t.record, `${at}.record`, (
          <select className="input" value={c.record} onChange={(e) => set({ record: e.target.value })}>
            {records.map((r) => <option key={r} value={r}>{r}</option>)}
          </select>
        ))}
        {field(t.expectValue, `${at}.expect`, <input className="input font-mono text-sm" maxLength={200} value={c.expect} onChange={(e) => set({ expect: e.target.value })} />)}
        {field(t.resolver, `${at}.resolver`, <input className="input font-mono text-sm" maxLength={260} value={c.resolver} placeholder="1.1.1.1" onChange={(e) => set({ resolver: e.target.value })} />)}
      </>
    )}
    {c.type === 'tls' && field(t.expectBanner, `${at}.expect`, <input className="input font-mono text-sm" maxLength={200} value={c.expect} onChange={(e) => set({ expect: e.target.value })} />)}
    {field(t.agent, `${at}.agent`, (
      <select className="input" value={c.agent} onChange={(e) => set({ agent: e.target.value })}>
        <option value="">{t.noAgent}</option>
        {agents.map((a) => <option key={a.Name} value={a.Name}>{a.Name}</option>)}
      </select>
    ))}
    <div className="grid grid-cols-2 items-end gap-3">
      {field(t.interval, `${at}.interval`, number(c.interval, (n) => set({ interval: n })))}
      {field(t.timeout, `${at}.timeout`, number(c.timeout, (n) => set({ timeout: n })))}
    </div>
    {c.type === 'http' && field(t.expectCode, `${at}.expectCode`, number(c.expectCode, (n) => set({ expectCode: n })))}
    {(c.type === 'http' || c.type === 'tls') && (
      <label data-changed={changed(`${at}.skipVerify`)} className="flex items-center gap-2 text-sm">
        <input type="checkbox" checked={c.skipVerify} onChange={(e) => set({ skipVerify: e.target.checked })} />
        {t.skipVerify}
      </label>
    )}
    <details data-changed={changed(`${at}.overrides`)} open={refused === `${at}.overrides` || undefined}>
      <summary className="cursor-pointer text-sm font-medium">{t.thresholds}</summary>
      {hint(`${at}.overrides`)}
      {statuses.filter((s) => s.builtin !== 'nodata' && s.builtin !== 'maintenance').map((s) => {
        const own = c.overrides?.[s.id]
        const label = statusName(s, language)
        return (
          <div key={s.id} className="mt-3 flex flex-col gap-1">
            <StatusBadge status={s} language={language} />
            <div className="grid grid-cols-2 items-end gap-3">
              <label className="flex flex-col text-sm">
                {t.times}
                <NumberField aria-label={`${label}: ${t.times}`} value={own?.count || ''}
                  placeholder={String(s.condition.count)} onChange={(e) => setOverride(s.id, { count: Number(e.target.value) })} />
              </label>
              {s.condition.kind === 'slower' && (
                <label className="flex flex-col text-sm">
                  {t.slowerThan}
                  <NumberField aria-label={`${label}: ${t.slowerThan}`} value={own?.ms || ''}
                    placeholder={String(s.condition.ms)} onChange={(e) => setOverride(s.id, { ms: Number(e.target.value) })} />
                </label>
              )}
              {s.condition.kind === 'expiring' && (
                <label className="flex flex-col text-sm">
                  {t.days}
                  <NumberField aria-label={`${label}: ${t.days}`} value={own?.days || ''}
                    placeholder={String(s.condition.days)} onChange={(e) => setOverride(s.id, { days: Number(e.target.value) })} />
                </label>
              )}
              {s.condition.kind === 'code' && (
                <label className="flex flex-col text-sm">
                  {t.codes}
                  <input className="input" maxLength={200} aria-label={`${label}: ${t.codes}`} value={own?.codes ?? ''}
                    placeholder={s.condition.codes} onChange={(e) => setOverride(s.id, { codes: e.target.value })} />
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
            {seen.last.code ? ` · ${t.code} ${seen.last.code}` : ''} · {new Date(seen.last.at).toLocaleTimeString(tag(language))}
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
    </>
  )
}
