import type { ReactNode } from 'react'
import type { Check, CheckState, Override, Status } from './api'
import { NumberField, Select } from './Controls'
import { languages, type Language } from './i18n'
import { daysLeft, memorySize } from './rules'
import { StatusBadge, statusName } from './StatusBadge'
import { tag } from './clock'

export const placeholders = { http: 'https://example.com/health', tcp: 'example.com:5432', tls: 'example.com:465', dns: 'example.com', ping: 'example.com', docker: 'web' }
const records = ['A', 'AAAA', 'CNAME', 'MX', 'TXT', 'NS']

type Props = {
  language: Language
  check: Check
  at: string // the check's place, as the server names refused values
  statuses: Status[]
  seen?: CheckState
  refused: string
  set: (change: Partial<Check>) => void
  setOverride: (status: number, change: Override) => void
  field: (label: string, name: string, control: ReactNode) => ReactNode
  hint: (name: string) => ReactNode
  changed: (name: string) => true | undefined
}

/** What a check has besides its plates: what it expects, how often it asks, thresholds, the last answer. */
export function CheckFields({ language, check: c, at, statuses, seen, refused, set, setOverride, field, hint, changed }: Props) {
  const t = languages[language]
  const number = (value: number | undefined, change: (n: number) => void) => (
    <NumberField value={value || ''} onChange={(e) => change(Number(e.target.value))} />
  )
  return (
    <>
    {hint(`${at}.id`)}
    {c.type === 'dns' && (
      <>
        {field(t.record, `${at}.record`, (
          <Select className="w-full" value={c.record} onChange={(e) => set({ record: e.target.value })}>
            {records.map((r) => <option key={r} value={r}>{r}</option>)}
          </Select>
        ))}
        {field(t.expectValue, `${at}.expect`, <input className="input font-mono text-sm" maxLength={200} value={c.expect} onChange={(e) => set({ expect: e.target.value })} />)}
        {field(t.resolver, `${at}.resolver`, <input className="input font-mono text-sm" maxLength={260} value={c.resolver} placeholder="1.1.1.1" onChange={(e) => set({ resolver: e.target.value })} />)}
      </>
    )}
    {c.type === 'tls' && field(t.expectBanner, `${at}.expect`, <input className="input font-mono text-sm" maxLength={200} value={c.expect} onChange={(e) => set({ expect: e.target.value })} />)}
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
      <div className="mt-3 flex flex-col gap-3">
      {statuses.filter((s) => s.builtin !== 'nodata' && s.builtin !== 'maintenance').map((s) => {
        const own = c.overrides?.[s.id]
        const label = statusName(s, language)
        return (
          <div key={s.id} className="flex flex-col gap-2 rounded-xl border border-slate-500/25 bg-slate-500/5 p-3">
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
      </div>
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
