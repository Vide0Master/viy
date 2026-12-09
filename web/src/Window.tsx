import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { ApiError, errorCode } from './api'
import type { Strings } from './i18n'
import { leave } from './leave'

/** A choice among many, drawn as a pill around a hidden box. */
export const choice = 'flex min-h-9 max-w-full cursor-pointer items-center gap-1.5 rounded-full px-3 py-1 ring-1 ring-slate-300 has-checked:bg-accent/15 has-checked:ring-2 has-checked:ring-accent-ink has-disabled:cursor-default has-disabled:opacity-70 has-focus-visible:outline-2 has-focus-visible:outline-accent-ink'

/** A form over the page; it closes once the server has taken it. */
export function Window({ t, title, send, onClose, children }: { t: Strings; title: string; send: (data: FormData) => Promise<unknown>; onClose: () => void; children: ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)
  useEffect(() => { if (!dialog.current!.open) dialog.current!.showModal() }, [])
  const close = () => void leave(dialog.current).then(onClose)
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setError(undefined)
    setBusy(true)
    try {
      await send(new FormData(e.currentTarget))
      close()
    } catch (err) {
      const field = err instanceof ApiError && err.code === 'invalid' ? err.field : ''
      setError(field ? `${t.errors.invalid}: ${(t.incidents.fields as Record<string, string>)[field] ?? t.fields.other}` : t.errors[errorCode(err)])
    }
    setBusy(false)
  }
  return createPortal(
    <dialog ref={dialog} aria-label={title} onClose={onClose} onCancel={(e) => { e.preventDefault(); close() }}
      className="card m-auto max-h-[calc(100dvh-2rem)] w-[min(34rem,calc(100%-2rem))] flex-col overflow-hidden border-0 p-0 text-sm text-inherit backdrop:bg-black/50 open:flex">
      <form onSubmit={submit} noValidate className="flex min-h-0 flex-col">
        <div className="flex items-center gap-2 px-5 pt-4 pb-2">
          <h2 className="min-w-0 flex-1 text-lg font-semibold break-words">{title}</h2>
          <button type="button" className="button-quiet" aria-label={t.close} onClick={close}>✕</button>
        </div>
        <div className="flex min-h-0 flex-col gap-3 overflow-y-auto px-5 py-2">{children}</div>
        <div className="flex flex-col gap-2 px-5 pt-2 pb-4">
          {error && <p role="alert" className="text-red-700">{error}</p>}
          <div className="flex justify-end gap-2">
            <button type="button" className="button-quiet" onClick={close}>{t.cancel}</button>
            <button className="button" disabled={busy}>{t.save}</button>
          </div>
        </div>
      </form>
    </dialog>,
    document.body,
  )
}
