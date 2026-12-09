import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { errorCode, request, type ErrorCode, type Telegram } from './api'
import { languages, type Language } from './i18n'
import { bindCommand } from './rules'
import { tag } from './clock'

const languageNames: Record<Language, string> = { en: 'English', uk: 'Українська', ru: 'Русский' }

export function Notifications({ language }: { language: Language }) {
  const t = languages[language]
  const a = t.alerts
  const [view, setView] = useState<Telegram>()
  const [error, setError] = useState<ErrorCode>()
  const [busy, setBusy] = useState(false)
  const [deleting, setDeleting] = useState(false)

  const load = useCallback(() => {
    // A lost session or server is reported by the rest of the page.
    request<Telegram>('GET', '/api/telegram').then(setView).catch(() => {})
  }, [])
  // The chat is bound from Telegram, so the page has to keep asking.
  useEffect(() => {
    load()
    const timer = setInterval(load, 3000)
    return () => clearInterval(timer)
  }, [load])

  async function send(method: string, path: string, body?: unknown) {
    setError(undefined)
    setBusy(true)
    try {
      setView(await request<Telegram>(method, path, body))
      return true
    } catch (err) {
      setError(errorCode(err))
      load() // with the details of what went wrong
      return false
    } finally {
      setBusy(false)
    }
  }

  async function saveToken(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = e.currentTarget
    if (await send('PUT', '/api/telegram/token', { token: String(new FormData(form).get('token')) })) form.reset()
  }

  if (!view) return null
  return (
    <section className="flex flex-col gap-3">
      <h3 className="text-base font-semibold">{a.title}</h3>
      {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}
      {view.lastError && (
        <p role="alert" className="rounded-xl border border-orange-300 bg-orange-50 px-4 py-2 break-words">
          {view.lastError === 'conflict' ? a.conflict : `${a.lastError}: ${view.lastError}`}
        </p>
      )}

      {!view.hasToken ? (
        <form onSubmit={saveToken} className="flex flex-col gap-1">
          <label htmlFor="bot-token" className="font-medium">{a.token}</label>
          <div className="flex flex-wrap gap-2">
            <input id="bot-token" name="token" type="password" className="input min-w-0 flex-1 font-mono" required autoComplete="off" />
            <button className="button" disabled={busy}>{t.save}</button>
          </div>
          <span className="text-sm text-slate-500">{a.tokenHint}</span>
        </form>
      ) : (
        <>
          <div>
            <div className="font-medium break-all">@{view.bot}</div>
            <div className="text-sm text-slate-500 break-words">{view.chat ? `${a.chat}: ${view.chat}` : a.noChat}</div>
            {view.chat && view.access && (
              <div role="status" className={`mt-1 text-sm ${view.access === 'ok' ? 'text-green-700' : 'text-orange-700'}`}>
                {view.access === 'ok' ? a.accessOk : a.accessNoDelete}
              </div>
            )}
          </div>
          <div className="flex flex-col gap-2 rounded-xl border border-slate-200 p-3">
            <div>
              <div className="font-medium">{t.adminChat.title}</div>
              <div className="text-sm break-words">{view.admin || t.adminChat.none}</div>
              <div className="text-sm text-slate-500">{t.adminChat.hint}</div>
            </div>
            <div className="flex flex-wrap gap-2">
              <button className="button-quiet" disabled={busy} onClick={() => void send('POST', '/api/telegram/admin/bind')}>{view.admin ? a.bindAnother : t.adminChat.bind}</button>
              {view.admin && (
                <>
                  <button className="button-quiet" disabled={busy} onClick={() => void send('POST', '/api/telegram/admin/test')}>{a.test}</button>
                  <button className="button-quiet" disabled={busy} onClick={() => void send('DELETE', '/api/telegram/admin')}>{t.adminChat.unbind}</button>
                </>
              )}
            </div>
            {view.code && view.forAdmin && <BindCode language={language} view={view} />}
          </div>
          <label className="flex flex-wrap items-center gap-2">
            <span className="font-medium">{a.messageLanguage}</span>
            <select className="rounded-xl border border-slate-300 px-2 py-1 text-sm" value={view.language} disabled={busy}
              onChange={(e) => void send('PUT', '/api/telegram/language', { language: e.target.value })}>
              {Object.entries(languageNames).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
            </select>
          </label>
          {view.code && !view.forAdmin && <BindCode language={language} view={view} />}
          <div className="flex flex-wrap gap-2">
            <button className="button" disabled={busy} onClick={() => void send('POST', '/api/telegram/bind')}>
              {view.chat ? a.bindAnother : a.bind}
            </button>
            {view.chat && (
              <>
                <button className="button-quiet" disabled={busy} onClick={() => void send('POST', '/api/telegram/test')}>{a.test}</button>
                <button className="button-quiet" disabled={busy} onClick={() => void send('DELETE', '/api/telegram/chat')}>{a.unbind}</button>
              </>
            )}
            {deleting ? (
              <span className="flex flex-wrap items-center gap-2">
                <span className="text-sm">{a.deleteAsk}</span>
                <button className="button-danger" onClick={() => { setDeleting(false); void send('DELETE', '/api/telegram/token') }}>{t.removeYes}</button>
                <button className="button-quiet" onClick={() => setDeleting(false)}>{t.cancel}</button>
              </span>
            ) : (
              <button className="button-quiet" onClick={() => setDeleting(true)}>{a.deleteToken}</button>
            )}
          </div>
        </>
      )}
    </section>
  )
}

function BindCode({ language, view }: { language: Language; view: Telegram }) {
  const a = languages[language].alerts
  return (
    <div className="rounded-xl border border-orange-300 bg-orange-50 p-4">
      <p>{a.sendThis}</p>
      <pre className="my-2 overflow-x-auto rounded-lg bg-slate-900 p-3 text-sm text-white">{bindCommand(view.bot, view.code!)}</pre>
      {/* The hint of a group's code would mislead for a private one, which has its own above. */}
      <p className="text-sm">{!view.forAdmin && `${a.bindHint} `}{a.validUntil} {new Date(view.codeExpires!).toLocaleTimeString(tag(language))}.</p>
    </div>
  )
}

/** Whether visitors may follow events through their browser. */
export function PushSection({ language }: { language: Language }) {
  const t = languages[language]
  const [enabled, setEnabled] = useState<boolean>()
  const [error, setError] = useState<string>()
  useEffect(() => {
    request<{ enabled: boolean }>('GET', '/api/push').then((p) => setEnabled(p.enabled)).catch((err) => setError(t.errors[errorCode(err)]))
  }, [t])
  async function save(value: boolean) {
    setError(undefined)
    try {
      setEnabled((await request<{ enabled: boolean }>('PUT', '/api/push', { enabled: value })).enabled)
    } catch (err) {
      setError(t.errors[errorCode(err)])
    }
  }
  return (
    <section className="flex flex-col gap-3">
      <h3 className="text-base font-semibold">{t.push.title}</h3>
      <label className="flex items-center gap-2 text-sm font-medium">
        <input type="checkbox" disabled={enabled === undefined} checked={!!enabled} onChange={(e) => void save(e.target.checked)} />
        {t.push.enable}
      </label>
      <span className="text-sm text-slate-500">{t.push.hint}</span>
      {error && <p role="alert" className="text-red-700">{error}</p>}
    </section>
  )
}
