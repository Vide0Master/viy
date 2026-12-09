import { NumberField } from './Controls'
import { useEffect, useState, type FormEvent } from 'react'
import { ApiError, errorCode, request, type ErrorCode, type Mail, type MailGuess } from './api'
import { languages, type Language } from './i18n'

const slow = 40_000 // looking servers up and talking to them takes longer than the rest

export function MailSection({ language }: { language: Language }) {
  const t = languages[language]
  const m = t.mail
  const [draft, setDraft] = useState<Mail>()
  const [error, setError] = useState<{ code: ErrorCode; field: string; detail: string }>()
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)

  const shown = (stored: Mail) => ({
    ...stored, password: '', port: stored.port || 587, security: stored.security || ('starttls' as const), pageUrl: stored.pageUrl || location.origin,
  })
  useEffect(() => {
    request<Mail>('GET', '/api/mail').then((stored) => setDraft(shown(stored))).catch(() => {})
  }, [])
  if (!draft) return null

  const set = (change: Partial<Mail>) => {
    setError(undefined)
    setNote('')
    setDraft((d) => ({ ...d!, ...change }))
  }

  async function run(action: () => Promise<string>) {
    setBusy(true)
    setError(undefined)
    setNote('')
    try {
      setNote(await action())
    } catch (err) {
      const api = err instanceof ApiError ? err : undefined
      setError({ code: errorCode(err), field: api?.field ?? '', detail: api?.detail ?? '' })
    } finally {
      setBusy(false)
    }
  }

  function save(e: FormEvent) {
    e.preventDefault()
    void run(async () => {
      setDraft(shown(await request<Mail>('PUT', '/api/mail', draft)))
      return m.saved
    })
  }

  const detect = () => void run(async () => {
    const address = draft.from.match(/[^\s<>]+@[^\s<>]+/)?.[0] ?? ''
    const guess = await request<MailGuess>('POST', '/api/mail/detect', { email: address }, slow)
    if (!guess.found) return m.notFound
    setDraft((d) => ({ ...d!, server: guess.server, port: guess.port, security: guess.security, login: guess.login }))
    return m.found
  })

  const hint = (field: keyof typeof m.fields) =>
    error?.field === field && <span role="alert" className="text-sm text-red-700">{m.fields[field]}</span>
  const label = 'flex min-w-0 flex-col gap-1 text-sm font-medium'
  const text = (field: 'server' | 'login' | 'from' | 'pageUrl' | 'name', name: string, placeholder = '') => (
    <label className={label}>
      {name}
      <input className="input font-normal" value={draft[field]} placeholder={placeholder} onChange={(e) => set({ [field]: e.target.value })} />
      {hint(field)}
    </label>
  )

  return (
    <section className="flex flex-col gap-3">
      <h3 className="text-base font-semibold">{m.title}</h3>
      <p className="text-sm text-slate-500">{m.intro}</p>
      <form onSubmit={save} noValidate className="flex flex-col gap-3">
        {text('from', m.from, 'viy@example.com')}
        {hint('email')}
        {text('name', m.name, 'Viy')}
        <button type="button" className="button-quiet self-start" disabled={busy} onClick={detect}>{m.detect}</button>
        {text('server', m.server, 'smtp.example.com')}
        <div className="grid grid-cols-2 items-start gap-3">
          <label className={label}>
            {m.port}
            <NumberField className="font-normal" value={draft.port || ''} onChange={(e) => set({ port: Number(e.target.value) })} />
            {hint('port')}
          </label>
          <label className={label}>
            {m.security}
            <select className="input font-normal" value={draft.security} onChange={(e) => set({ security: e.target.value as Mail['security'] })}>
              <option value="starttls">STARTTLS</option>
              <option value="tls">TLS</option>
              <option value="none">{m.none}</option>
            </select>
          </label>
        </div>
        {text('login', m.login)}
        <label className={label}>
          {t.password}
          <input type="password" className="input font-normal" autoComplete="off" value={draft.password ?? ''}
            placeholder={draft.hasPassword ? m.unchanged : ''} onChange={(e) => set({ password: e.target.value })} />
          {hint('password')}
        </label>
        {text('pageUrl', m.pageUrl)}
        <span className="text-sm text-slate-500">{m.pageUrlHint}</span>
        <label className="flex items-center gap-2 text-sm font-medium">
          <input type="checkbox" checked={!!draft.subscriptions} onChange={(e) => set({ subscriptions: e.target.checked })} />
          {m.subscriptions}
        </label>
        <span className="text-sm text-slate-500">{m.subscriptionsHint}</span>
        {error && <p role="alert" className="text-red-700 break-words">{t.errors[error.code]}{error.detail && `: ${error.detail}`}</p>}
        <p role="status" className="text-sm text-slate-600">{note}</p>
        <div className="flex flex-wrap gap-2">
          <button className="button" disabled={busy}>{t.save}</button>
          <button type="button" className="button-quiet" disabled={busy}
            onClick={() => void run(async () => { await request('POST', '/api/mail/test', undefined, slow); return m.sent })}>{m.test}</button>
          <button type="button" className="button-quiet" disabled={busy}
            onClick={() => void run(async () => { setDraft(shown(await request<Mail>('DELETE', '/api/mail'))); return '' })}>{t.remove}</button>
        </div>
      </form>
    </section>
  )
}
