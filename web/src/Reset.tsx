import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { errorCode, request, type ErrorCode } from './api'
import type { Strings } from './i18n'

const field = 'flex flex-col gap-1'
const panel = 'mx-auto flex max-w-sm flex-col gap-4'

/** Asks for a reset letter. The answer is the same whoever is asked about. */
export function Forgot({ t, language, onBack }: { t: Strings; language: string; onBack: () => void }) {
  const [done, setDone] = useState(false)
  const [error, setError] = useState<ErrorCode>()
  const [busy, setBusy] = useState(false)
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const email = String(new FormData(e.currentTarget).get('email'))
    setBusy(true)
    setError(undefined)
    try {
      await request('POST', '/api/password/forgot', { email, language })
      setDone(true)
    } catch (err) {
      setError(errorCode(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <form onSubmit={submit} className={panel}>
      <h1 className="text-xl font-semibold">{t.reset.title}</h1>
      <label className={field}>
        <span className="font-medium">{t.email}</span>
        <input className="input" name="email" type="email" required autoComplete="username" />
      </label>
      {done && <p role="status">{t.reset.sent}</p>}
      {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}
      <button className="button" disabled={busy}>{t.reset.send}</button>
      <button type="button" className="button-quiet" onClick={onBack}>{t.cancel}</button>
    </form>
  )
}

/** Where the link from the letter leads; the token is the part of the address after "#". */
export function NewPassword({ t, canLogin, onDone }: { t: Strings; canLogin: boolean; onDone: () => void }) {
  const [token] = useState(() => location.hash.slice(1))
  const [done, setDone] = useState(false)
  const [error, setError] = useState<ErrorCode>()
  const [busy, setBusy] = useState(false)
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const password = String(new FormData(e.currentTarget).get('password'))
    setBusy(true)
    setError(undefined)
    try {
      await request('POST', '/api/password/reset', { token, password })
      // The spent token need not stay in the browser's history.
      history.replaceState(null, '', location.pathname)
      setDone(true)
      onDone()
    } catch (err) {
      setError(errorCode(err))
    } finally {
      setBusy(false)
    }
  }
  if (!canLogin) return <p role="alert" className="mx-auto max-w-sm">{t.errors.insecure}</p>
  if (done)
    return (
      <div className={panel}>
        <p role="status">{t.reset.done}</p>
        <Link className="button self-start" to="/admin">{t.login}</Link>
      </div>
    )
  return (
    <form onSubmit={submit} className={panel}>
      <h1 className="text-xl font-semibold">{t.reset.title}</h1>
      <label className={field}>
        <span className="font-medium">{t.reset.newPassword}</span>
        <input className="input" name="password" type="password" required autoComplete="new-password" />
        <span className="text-sm text-slate-500">{t.passwordHint}</span>
      </label>
      {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}
      <button className="button" disabled={busy}>{t.save}</button>
    </form>
  )
}
