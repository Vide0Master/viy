import { IconBell, IconBellCheck, IconMail } from '@tabler/icons-react'
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Link } from 'react-router'
import { ApiError, errorCode, request, type ErrorCode } from './api'
import { languages, type Language } from './i18n'
import { canPush, currentPush, needsHomeScreen, newPush } from './push'

/** Where a visitor asked to have their address kept; it never leaves this browser except to subscribe. */
const remembered = 'viy.email'

/** What may be followed with: by mail, and with the key browsers subscribe with. */
export type Ways = { mail: boolean; push?: string }

function Popup({ title, close, onClose, children }: { title: string; close: string; onClose: () => void; children: ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null)
  useEffect(() => { if (!dialog.current!.open) dialog.current!.showModal() }, [])
  return createPortal(
    <dialog ref={dialog} aria-label={title} onClose={onClose}
      className="card m-auto w-[min(24rem,calc(100%-2rem))] border-0 p-5 text-inherit backdrop:bg-black/50">
      <div className="flex flex-col gap-3 text-sm">
        <div className="flex items-start gap-3">
          <h2 className="min-w-0 flex-1 text-lg font-semibold break-words">{title}</h2>
          <button type="button" className="button-quiet" aria-label={close} onClick={onClose}>✕</button>
        </div>
        {children}
      </div>
    </dialog>,
    document.body,
  )
}

/** Asks to hear of one incident or maintenance. */
export function Follow({ kind, id, ways, language }: { kind: 'incident' | 'maintenance'; id: number; ways: Ways; language: Language }) {
  const t = languages[language]
  const w = t.follow
  const key = `${kind}-${id}`
  const [popup, setPopup] = useState<'mail' | 'allow' | 'blocked' | 'ios'>()
  const [note, setNote] = useState<{ text: string; change?: boolean }>()
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)
  const [on, setOn] = useState(false)
  const bell = !!ways.push && (canPush() || needsHomeScreen())

  // The server is asked what this browser follows: it forgets what has ended.
  useEffect(() => {
    if (!ways.push) return
    void currentPush()
      .then(async (s) => s && setOn((await request<string[]>('POST', '/api/push/following', { endpoint: s.endpoint })).includes(key)))
      .catch(() => {})
  }, [key, ways.push])
  useEffect(() => {
    if (!note) return
    const timer = setTimeout(() => setNote(undefined), 8000)
    return () => clearTimeout(timer)
  }, [note])

  async function run(act: () => Promise<void>) {
    setBusy(true)
    setError(undefined)
    try {
      await act()
    } catch (err) {
      const code: ErrorCode = errorCode(err)
      // Anything that is not the server's answer is the browser refusing to subscribe.
      const refused = err instanceof DOMException || err instanceof ApiError && (err.field === 'endpoint' || err.field === 'keys')
      setError(refused ? w.failed : code === 'invalid' ? w.badEmail : t.errors[code])
    }
    setBusy(false)
  }

  const send = (email: string, keep: boolean) => run(async () => {
    await request('POST', '/api/subscribe', { kind, id, email, language })
    if (keep) localStorage.setItem(remembered, email)
    else localStorage.removeItem(remembered)
    setPopup(undefined)
    setNote({ text: w.sent.replace('{}', email), change: true })
  })
  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    void send(String(data.get('email')).trim(), data.has('remember'))
  }
  function byMail() {
    const email = localStorage.getItem(remembered)
    if (email) void send(email, true)
    else setPopup('mail')
  }

  const subscribe = () => run(async () => {
    const device = await newPush(ways.push!)
    await request('POST', '/api/push/subscribe', { kind, id, language, device })
    setOn(true)
    setPopup(undefined)
    setNote({ text: w.pushOn })
  })
  const allow = () => run(async () => {
    const answer = await Notification.requestPermission()
    if (answer === 'granted') return subscribe()
    setPopup(answer === 'denied' ? 'blocked' : undefined)
  })
  function byBrowser() {
    if (needsHomeScreen()) return setPopup('ios')
    if (on) {
      return void run(async () => {
        const s = await currentPush()
        if (s) await request('POST', '/api/push/unsubscribe', { endpoint: s.endpoint, kind, id })
        setOn(false)
      })
    }
    if (Notification.permission === 'granted') void subscribe()
    else setPopup(Notification.permission === 'denied' ? 'blocked' : 'allow')
  }
  const close = () => { setPopup(undefined); setError(undefined) }

  if (!ways.mail && !bell) return null
  const button = 'button-quiet inline-flex items-center gap-1.5'
  const Bell = on ? IconBellCheck : IconBell
  return (
    <div className="flex flex-wrap items-center gap-2 text-sm">
      <span className="text-slate-500">{w.follow}</span>
      {ways.mail && <button type="button" className={button} disabled={busy} onClick={byMail}><IconMail aria-hidden="true" className="size-4" />{w.byMail}</button>}
      {bell && (
        <button type="button" className={`${button} ${on ? '!bg-green-700 !text-white' : ''}`} aria-pressed={on} disabled={busy} onClick={byBrowser}>
          <Bell aria-hidden="true" className="size-4" />{on ? w.browserOn : w.byBrowser}
        </button>
      )}
      {error && !popup && <p role="alert" className="w-full text-red-700">{error}</p>}
      {popup === 'mail' && (
        <Popup title={w.mailTitle} close={t.files.done} onClose={close}>
          <form onSubmit={submit} noValidate className="flex flex-col gap-3">
            <input className="input" name="email" type="email" autoComplete="email" aria-label={t.email} placeholder={t.email}
              defaultValue={localStorage.getItem(remembered) ?? ''} />
            <label className="flex items-center gap-2"><input type="checkbox" name="remember" defaultChecked={!!localStorage.getItem(remembered)} />{w.remember}</label>
            <p className="text-slate-500">{w.mailUse}</p>
            {error && <p role="alert" className="text-red-700">{error}</p>}
            <button className="button self-start" disabled={busy}>{w.send}</button>
          </form>
        </Popup>
      )}
      {popup === 'allow' && (
        <Popup title={w.pushTitle} close={t.files.done} onClose={close}>
          <p>{w.pushUse}</p>
          {error && <p role="alert" className="text-red-700">{error}</p>}
          <button type="button" className="button self-start" disabled={busy} onClick={() => void allow()}>{w.allow}</button>
        </Popup>
      )}
      {(popup === 'blocked' || popup === 'ios') && (
        <Popup title={w.pushTitle} close={t.files.done} onClose={close}>
          <p>{popup === 'ios' ? w.ios : w.blocked}</p>
        </Popup>
      )}
      {note && createPortal(
        <div role="status" className="card appear fixed inset-x-4 bottom-4 z-30 mx-auto flex max-w-md items-center gap-3 px-4 py-3 text-sm">
          <span className="min-w-0 flex-1 break-words">{note.text}</span>
          {note.change && <button type="button" className="button-quiet" onClick={() => { setNote(undefined); setPopup('mail') }}>{w.change}</button>}
        </div>,
        document.body,
      )}
    </div>
  )
}

/** What this browser keeps and may be sent, and how to take it back. */
export function Privacy({ language }: { language: Language }) {
  const t = languages[language]
  const p = t.privacy
  const [email, setEmail] = useState(() => localStorage.getItem(remembered))
  const [push, setPush] = useState<PushSubscription | null>()
  const [error, setError] = useState<ErrorCode>()
  useEffect(() => { void currentPush().then(setPush).catch(() => setPush(null)) }, [])
  async function off() {
    setError(undefined)
    try {
      // The server first: once the browser lets go, the endpoint is gone.
      await request('POST', '/api/push/unsubscribe', { endpoint: push!.endpoint })
      await push!.unsubscribe()
      setPush(null)
    } catch (err) {
      setError(errorCode(err))
    }
  }
  return (
    <div className="mx-auto flex max-w-lg flex-col gap-4 text-sm">
      <h1 className="text-xl font-semibold">{p.title}</h1>
      <section className="card flex flex-col items-start gap-2 p-4">
        <h2 className="font-semibold">{p.address}</h2>
        {email ? <p className="break-all">{email}</p> : <p className="text-slate-500">{p.noAddress}</p>}
        {email && <button type="button" className="button-quiet" onClick={() => { localStorage.removeItem(remembered); setEmail(null) }}>{p.forget}</button>}
        <p className="text-slate-500">{p.letters}</p>
      </section>
      <section className="card flex flex-col items-start gap-2 p-4">
        <h2 className="font-semibold">{p.push}</h2>
        {push === null && <p className="text-slate-500">{p.noPush}</p>}
        {push && <button type="button" className="button-quiet" onClick={() => void off()}>{p.off}</button>}
        {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}
        <p className="text-slate-500">{p.permission}</p>
      </section>
      <Link className="underline" to="/">{t.publicPage}</Link>
    </div>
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
