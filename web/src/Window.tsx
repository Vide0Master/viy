import { useRef, useState, type FormEvent, type ReactNode } from 'react'
import { ApiError, errorCode } from './api'
import type { Strings } from './i18n'
import { leave } from './leave'
import { Actions, Modal } from './Modal'
import { Button } from './Controls'

/** A choice among many, drawn as a pill around a hidden box. */
export const choice = 'flex max-w-full cursor-pointer items-center gap-1.5 rounded-full px-3 py-1.5 text-sm ring-1 ring-slate-300 has-checked:bg-accent/15 has-checked:ring-2 has-checked:ring-accent-ink has-disabled:cursor-default has-disabled:opacity-70 has-focus-visible:outline-2 has-focus-visible:outline-accent-ink'

/** A form over the page; it closes once the server has taken it. */
export function Window({ t, title, send, onClose, children }: { t: Strings; title: string; send: (data: FormData) => Promise<unknown>; onClose: () => void; children: ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)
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
  return (
    <Modal ref={dialog} t={t} label={title} title={title} onCancel={close} onSubmit={submit}
      footer={<Actions error={error}><Button type="button" onClick={close}>{t.cancel}</Button><Button variant="primary" disabled={busy}>{t.save}</Button></Actions>}>
      {children}
    </Modal>
  )
}
