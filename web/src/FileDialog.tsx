import { useEffect, useRef, useState, type DragEvent, type ReactNode } from 'react'

type Props = {
  title: string
  closeLabel: string
  hint: string
  or: string
  accept: string
  open: boolean
  onClose: () => void
  onFile: (file: File) => void
  /** What to do with a chosen file; the drop zone stands in until there is something. */
  children?: ReactNode
}

/** Choosing a file takes the whole screen: drop it anywhere on it, or click the zone. */
export function FileDialog({ title, closeLabel, hint, or, accept, open, onClose, onFile, children }: Props) {
  const dialog = useRef<HTMLDialogElement>(null)
  const [over, setOver] = useState(false)
  useEffect(() => {
    if (open && !dialog.current!.open) dialog.current!.showModal()
    if (!open && dialog.current!.open) dialog.current!.close()
  }, [open])
  const drag = (e: DragEvent) => {
    e.preventDefault()
    setOver(true)
  }
  const take = (file?: File) => { if (file) onFile(file) }
  return (
    <dialog ref={dialog} className="full" aria-label={title} onDragOver={drag} onDragEnter={drag}
      onDragLeave={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node)) setOver(false) }}
      onDrop={(e) => { e.preventDefault(); setOver(false); take(e.dataTransfer.files[0]) }}
      // A dialog may stand inside another; its closing is not the outer one's.
      onCancel={(e) => e.stopPropagation()} onClose={(e) => { e.stopPropagation(); if (open) onClose() }}>
      <div className="mx-auto flex h-full w-full max-w-2xl flex-col gap-4">
        <div className="flex items-center gap-3">
          <h2 className="min-w-0 flex-1 text-lg font-semibold break-words">{title}</h2>
          <button type="button" className="button-quiet" aria-label={closeLabel} onClick={onClose}>✕</button>
        </div>
        {children || (
          <label className={`flex flex-1 cursor-pointer flex-col items-center justify-center gap-2 rounded-3xl border-2 border-dashed p-6 text-center transition focus-within:border-accent-ink ${over ? 'border-accent-ink bg-accent/10' : 'border-slate-500/40'}`}>
            <strong className="text-xl">{hint}</strong>
            <span className="text-sm text-slate-500">{or}</span>
            <input type="file" accept={accept} className="sr-only" onChange={(e) => { take(e.target.files?.[0]); e.target.value = '' }} />
          </label>
        )}
      </div>
    </dialog>
  )
}
