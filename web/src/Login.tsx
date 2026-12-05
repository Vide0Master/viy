import { useState, type FormEvent } from 'react'
import { errorCode, request, type ErrorCode } from './api'
import type { Strings } from './i18n'

type Props = { t: Strings; register: boolean; canLogin: boolean; onDone: () => void }

export function Login({ t, register, canLogin, onDone }: Props) {
  const [error, setError] = useState<ErrorCode>()
  const [busy, setBusy] = useState(false)

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = Object.fromEntries(new FormData(e.currentTarget))
    setBusy(true)
    setError(undefined)
    try {
      await request('POST', register ? '/api/setup' : '/api/login', form)
      onDone()
    } catch (err) {
      setError(errorCode(err))
    } finally {
      setBusy(false)
    }
  }

  // The server would refuse it anyway; do not let a password leave in the clear.
  if (!canLogin) return <p role="alert" className="mx-auto max-w-sm">{t.errors.insecure}</p>

  return (
    <form onSubmit={submit} className="mx-auto flex max-w-sm flex-col gap-4">
      <h1 className="text-xl font-semibold">{register ? t.registerTitle : t.loginTitle}</h1>
      {register && (
        <label className="flex flex-col gap-1">
          <span className="font-medium">{t.secret}</span>
          <input className="input font-mono" name="secret" required autoComplete="off" />
          <span className="text-sm text-slate-500">{t.registerHint}</span>
        </label>
      )}
      <label className="flex flex-col gap-1">
        <span className="font-medium">{t.email}</span>
        <input className="input" name="email" type="email" required autoComplete="username" />
      </label>
      <label className="flex flex-col gap-1">
        <span className="font-medium">{t.password}</span>
        <input className="input" name="password" type="password" required
          autoComplete={register ? 'new-password' : 'current-password'} />
        {register && <span className="text-sm text-slate-500">{t.passwordHint}</span>}
      </label>
      {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}
      <button className="button" disabled={busy}>{register ? t.register : t.login}</button>
    </form>
  )
}
