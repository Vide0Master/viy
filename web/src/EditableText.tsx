import { IconPencil } from '@tabler/icons-react'
import { useRef, useState, type ReactNode } from 'react'
import { errorCode, type ErrorCode } from './api'
import { IconButton, markClass, useMark } from './Controls'
import type { Strings } from './i18n'

const codes = ['en', 'uk', 'ru'] as const
export type Text = { name: string; translations?: Record<string, string> }

const labels = (t: Strings, c: '' | (typeof codes)[number]) => (c ? c.toUpperCase() : t.mainText)

/**
 * The language plate: closed it shows the language being edited; opened, a vertical list drops from the plate's place, the
 * main text first where the plate was, and the highlight flows from one language to another. Choosing closes it.
 */
function LanguagePlate({ t, lang, marked, onPick }: { t: Strings; lang: '' | (typeof codes)[number]; marked?: Record<string, string>; onPick: (c: '' | (typeof codes)[number]) => void }) {
  const [open, setOpen] = useState(false)
  const [up, setUp] = useState(false)
  const { box, mark } = useMark<HTMLSpanElement>('[aria-pressed="true"]', [lang, open])
  const plate = useRef<HTMLButtonElement>(null)
  return (
    <span className="relative inline-flex" onMouseDown={(e) => e.preventDefault()} onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOpen(false) }}>
      <button ref={plate} type="button" aria-haspopup="listbox" aria-expanded={open} aria-label={t.translations} onClick={(e) => {
          // Where there is room: below the plate, else above it, the main text still first from the plate's side.
          setUp(e.currentTarget.getBoundingClientRect().bottom + 112 > window.innerHeight)
          setOpen(true)
        }}
        className="w-12 cursor-pointer rounded-lg bg-slate-500/12 px-2 py-0.5 text-center text-xs font-medium transition hover:bg-slate-500/20 data-[open]:opacity-0" data-open={open ? '' : undefined}>
        {labels(t, lang)}
      </button>
      <span ref={box} role="group" aria-label={t.translations} aria-hidden={!open} inert={!open}
        className={`absolute left-0 z-20 flex w-12 ${up ? 'bottom-0 origin-bottom-left flex-col-reverse' : 'top-0 origin-top-left flex-col'} rounded-lg border border-slate-500/25 bg-card p-0.5 text-xs font-medium shadow-lg transition duration-200 ${open ? 'scale-100 opacity-100' : 'pointer-events-none scale-90 opacity-0'}`}>
        <span ref={mark} className={`${markClass} !rounded-md`} hidden />
        {(['', ...codes] as const).map((c) => (
          <button key={c} type="button" aria-pressed={lang === c} onClick={() => { onPick(c); setOpen(false); if (box.current?.contains(document.activeElement)) plate.current?.focus() }}
            className="relative cursor-pointer rounded-md px-2 py-0.5 text-center whitespace-nowrap transition aria-pressed:text-on-accent">
            {labels(t, c)}{c && marked?.[c] ? ' •' : ''}
          </button>
        ))}
      </span>
    </span>
  )
}

/**
 * A name edited where it stands: a pencil without a button look at the end of the text; pressed, the text itself becomes the
 * field (same size and font, no box), with the plate of languages on its left when it has translations. Enter or leaving
 * saves, Escape drops. `always` keeps it in editing, passing every change to `onChange` (a thing not yet saved).
 */
export function EditableText({ t, value, translations, label, shown, className = '', maxLength = 80, pattern, translated, always, onSave, onChange }: {
  t: Strings; value: string; translations?: Record<string, string>; label: string
  shown?: ReactNode // what is read instead of the plain value
  className?: string; maxLength?: number; pattern?: RegExp
  translated?: boolean // has translations: the plate of languages is on
  always?: boolean
  onSave?: (text: Text) => Promise<unknown> | void
  onChange?: (change: Partial<Text>) => void
}) {
  const [draft, setDraft] = useState<Text>()
  const [lang, setLang] = useState<'' | (typeof codes)[number]>('')
  const [error, setError] = useState<ErrorCode>()
  const box = useRef<HTMLSpanElement>(null)
  const closing = useRef(false)
  const editing = always || draft !== undefined
  const cur: Text = always ? { name: value, translations } : (draft ?? { name: value, translations })
  const text = lang ? cur.translations?.[lang] ?? '' : cur.name
  const set = (change: Partial<Text>) => (always ? onChange?.(change) : setDraft({ ...cur, ...change }))

  async function finish(save: boolean) {
    if (closing.current || always) return
    closing.current = true
    try {
      const name = cur.name.trim()
      const same = name === value && JSON.stringify(cur.translations ?? {}) === JSON.stringify(translations ?? {})
      if (save && name && !same) {
        if (pattern && !pattern.test(name)) throw new Error('pattern')
        await onSave?.({ name, translations: cur.translations })
      }
      setDraft(undefined)
      setLang('')
      setError(undefined)
    } catch (err) {
      // It stays open, so that the text can be mended.
      setError(err instanceof Error && err.message === 'pattern' ? 'bad_request' : errorCode(err))
    } finally {
      closing.current = false
    }
  }

  if (!editing) {
    return (
      <span className={`inline-flex min-w-0 items-center gap-1 ${className}`}>
        <span className="min-w-0 break-words">{shown ?? value}</span>
        <IconButton label={label} icon={<IconPencil aria-hidden="true" className="size-4" />} onClick={() => { setDraft({ name: value, translations }); setError(undefined) }} />
      </span>
    )
  }
  return (
    <span ref={box} className={`inline-flex min-w-0 flex-wrap items-center gap-2 ${className}`}
      onBlur={(e) => { if (!box.current?.contains(e.relatedTarget as Node | null)) void finish(true) }}>
      {translated && <LanguagePlate t={t} lang={lang} marked={cur.translations} onPick={setLang} />}
      <input aria-label={label} maxLength={maxLength} lang={lang || undefined} autoFocus={!always} value={text} size={1}
        placeholder={lang ? cur.name : undefined} style={{ width: `${Math.max(8, text.length + 1)}ch` }}
        className="min-w-0 max-w-full border-b border-accent-ink bg-transparent text-[length:inherit] font-[inherit] outline-none"
        onFocus={(e) => { if (!always && !lang) e.currentTarget.select() }}
        onChange={(e) => set(lang ? { translations: { ...cur.translations, [lang]: e.target.value } } : { name: e.target.value })}
        onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); void finish(true) } if (e.key === 'Escape') void finish(false) }} />
      {error && <span role="alert" className="text-sm font-normal text-red-700">{t.errors[error]}</span>}
    </span>
  )
}
