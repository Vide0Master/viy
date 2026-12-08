import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { errorCode, request, type ErrorCode } from './api'
import { languages, type Language } from './i18n'

/** Asks to hear of one incident or maintenance by mail. The answer is the same whoever is asked about. */
export function Follow({ kind, id, language }: { kind: 'incident' | 'maintenance'; id: number; language: Language }) {
  const t = languages[language]
  const [done, setDone] = useState(false)
  const [error, setError] = useState<ErrorCode>()
  const [busy, setBusy] = useState(false)
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const email = String(new FormData(e.currentTarget).get('email'))
    setBusy(true)
    setError(undefined)
    try {
      await request('POST', '/api/subscribe', { kind, id, email, language })
      setDone(true)
    } catch (err) {
      setError(errorCode(err))
    }
    setBusy(false)
  }
  return (
    <details className="text-sm">
      <summary className="button-quiet inline-block">{t.follow.button}</summary>
      {done ? (
        <p role="status" className="mt-2">{t.follow.sent}</p>
      ) : (
        <form onSubmit={submit} noValidate className="mt-2 flex flex-wrap gap-2">
          <input className="input min-w-48 flex-1" name="email" type="email" autoComplete="email" aria-label={t.email} placeholder={t.email} />
          <button className="button" disabled={busy}>{t.follow.send}</button>
          {error && <p role="alert" className="w-full text-red-700">{error === 'invalid' ? t.follow.badEmail : t.errors[error]}</p>}
        </form>
      )}
    </details>
  )
}

/** Where the links of letters lead: "#confirm:token" or "#unsubscribe:token". Nothing happens until the button. */
export function Subscription({ language }: { language: Language }) {
  const t = languages[language]
  const [[action, token]] = useState(() => location.hash.slice(1).split(':'))
  const [title, setTitle] = useState<string>()
  const [error, setError] = useState<ErrorCode>()
  const [busy, setBusy] = useState(false)
  const leaving = action === 'unsubscribe'
  async function act() {
    setBusy(true)
    setError(undefined)
    try {
      setTitle((await request<{ title: string }>('POST', `/api/subscription/${leaving ? 'unsubscribe' : 'confirm'}`, { token })).title)
    } catch (err) {
      setError(errorCode(err))
    }
    setBusy(false)
  }
  return (
    <div className="card mx-auto flex max-w-sm flex-col gap-4 p-5">
      <h1 className="text-xl font-semibold">{leaving ? t.follow.leave : t.follow.confirmTitle}</h1>
      {title !== undefined ? (
        <p role="status" className="break-words">{leaving ? t.follow.left : t.follow.confirmed}: {title}</p>
      ) : (
        <button type="button" className="button" disabled={busy} onClick={act}>{leaving ? t.follow.leave : t.follow.confirm}</button>
      )}
      {error && <p role="alert" className="text-red-700">{error === 'not_found' ? t.follow.gone : t.errors[error]}</p>}
      <Link className="underline" to="/">{t.publicPage}</Link>
    </div>
  )
}
