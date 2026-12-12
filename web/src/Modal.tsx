import { useEffect, type DragEvent, type ReactNode, type Ref } from 'react'
import { createPortal } from 'react-dom'
import type { Strings } from './i18n'
import { Button } from './Controls'

const widths = { sm: 'w-[min(24rem,calc(100%-2rem))]', md: 'w-[min(34rem,calc(100%-2rem))]', lg: 'w-[min(42rem,calc(100%-2rem))]' }

type Props = {
  t: Strings
  /** What a screen reader calls it. */
  label: string
  title: ReactNode
  /** Under the title, still when the body scrolls: tabs. */
  sub?: ReactNode
  /** The buttons at the bottom; `Actions` lays them out. */
  footer?: ReactNode
  size?: keyof typeof widths
  /** Fixed height, for a body that changes its length; the whole screen on a phone. */
  tall?: boolean
  /** The caller keeps the ref to fade the popup out before it unmounts it. */
  ref: Ref<HTMLDialogElement>
  /** The close button and Escape. */
  onCancel: () => void
  /** Set when the popup stands for a form. */
  onSubmit?: (e: React.FormEvent<HTMLFormElement>) => void
  /** For a file dragged onto it. */
  onDrop?: (e: DragEvent) => void
  onDragOver?: (e: DragEvent) => void
  onDragLeave?: (e: React.DragEvent<HTMLDialogElement>) => void
  children: ReactNode
}

/** A form when the popup stands for one, else a plain box. */
function Wrap({ onSubmit, className, children }: { onSubmit?: Props['onSubmit']; className: string; children: ReactNode }) {
  return onSubmit ? <form onSubmit={onSubmit} noValidate className={className}>{children}</form> : <div className={className}>{children}</div>
}

/** Every popup of the site: a card over a dimmed page, a title with a close button, a body that scrolls, buttons at the bottom. */
export function Modal({ t, label, title, sub, footer, size = 'md', tall, ref, onCancel, onSubmit, onDrop, onDragOver, onDragLeave, children }: Props) {
  useEffect(() => {
    const el = typeof ref === 'object' && ref ? ref.current : null
    if (el && !el.open) el.showModal()
  }, [ref])
  return createPortal(
    <dialog ref={ref} aria-label={label} onDragEnter={onDragOver} onDragOver={onDragOver} onDragLeave={onDragLeave} onDrop={onDrop}
      // A popup may stand inside another one; its closing is not the outer one's.
      onCancel={(e) => { e.preventDefault(); e.stopPropagation(); onCancel() }} onClose={(e) => e.stopPropagation()}
      className={`card m-auto max-h-[calc(100dvh-2rem)] flex-col overflow-hidden border-0 p-0 text-sm text-inherit backdrop:bg-black/50 open:flex ${widths[size]} ${tall ? 'h-[min(46rem,calc(100dvh-2rem))] max-sm:h-dvh max-sm:max-h-none max-sm:w-full max-sm:max-w-none max-sm:rounded-none' : ''}`}>
      <Wrap onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        <div className={`flex flex-col gap-3 px-5 pt-4 ${sub ? 'border-b border-slate-200 pb-3' : 'pb-2'}`}>
          <div className="flex items-center gap-2">
            <h2 className="min-w-0 flex-1 text-lg font-semibold break-words">{title}</h2>
            <Button type="button" aria-label={t.close} onClick={onCancel}>✕</Button>
          </div>
          {sub}
        </div>
        <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto px-5 py-3">{children}</div>
        {footer && <div className="flex flex-col gap-2 px-5 pt-2 pb-4">{footer}</div>}
      </Wrap>
    </dialog>,
    document.body,
  )
}

/** The foot of a popup: what went wrong, then the buttons on the right; `aside` stays on the left. */
export function Actions({ error, aside, children }: { error?: string; aside?: ReactNode; children: ReactNode }) {
  return (
    <>
      {error && <p role="alert" className="text-red-700">{error}</p>}
      <div className="flex flex-wrap items-center justify-end gap-2">
        {aside && <span className="mr-auto">{aside}</span>}
        {children}
      </div>
    </>
  )
}
