import { useRef, useState, type DragEvent, type ReactNode } from 'react'
import type { Strings } from './i18n'
import { leave } from './leave'
import { Modal } from './Modal'

type Props = {
  t: Strings
  title: string
  hint: string
  or: string
  accept: string
  open: boolean
  onClose: () => void
  onFile: (file: File) => void
  /** What to do with a chosen file; the drop zone stands in until there is something. */
  children?: ReactNode
  /** The buttons for a chosen file. */
  footer?: ReactNode
}

/** Choosing a file is a popup like any other: drop the file on it, or click the zone. */
export function FileDialog({ t, title, hint, or, accept, open, onClose, onFile, children, footer }: Props) {
  const dialog = useRef<HTMLDialogElement>(null)
  const [over, setOver] = useState(false)
  if (!open) return null
  const close = () => void leave(dialog.current).then(onClose)
  const drag = (e: DragEvent) => {
    e.preventDefault()
    setOver(true)
  }
  const take = (file?: File) => { if (file) onFile(file) }
  return (
    <Modal ref={dialog} t={t} size="lg" tall label={title} title={title} onCancel={close} footer={children ? footer : undefined}
      onDragOver={drag} onDragLeave={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node)) setOver(false) }}
      onDrop={(e) => { e.preventDefault(); setOver(false); take(e.dataTransfer.files[0]) }}>
      {children || (
        <label className={`flex flex-1 cursor-pointer flex-col items-center justify-center gap-2 rounded-2xl border-2 border-dashed p-6 text-center transition focus-within:border-accent-ink ${over ? 'border-accent-ink bg-accent/10' : 'border-slate-500/40'}`}>
          <strong className="text-xl">{hint}</strong>
          <span className="text-sm text-slate-500">{or}</span>
          <input type="file" accept={accept} className="sr-only" onChange={(e) => { take(e.target.files?.[0]); e.target.value = '' }} />
        </label>
      )}
    </Modal>
  )
}
