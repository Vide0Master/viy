// One field for a text and its translations: small switches pick which of them is being written.
import { useId, useState } from 'react'
import type { Strings } from './i18n'

const codes = ['en', 'uk', 'ru'] as const

type Props = {
  t: Strings
  label: string
  value: string
  translations?: Record<string, string>
  placeholder?: string
  onChange: (change: { name?: string; translations?: Record<string, string> }) => void
}

export function LocalizedInput({ t, label, value, translations = {}, placeholder, onChange }: Props) {
  const [code, setCode] = useState<'' | (typeof codes)[number]>('')
  const id = useId()
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <div className="flex flex-wrap items-end justify-between gap-2">
        <label htmlFor={id} className="text-sm font-medium">{label}</label>
        <div role="group" aria-label={t.translations} className="flex gap-1 text-xs font-normal">
          {(['', ...codes] as const).map((c) => (
            <button key={c} type="button" aria-pressed={code === c} onClick={() => setCode(c)}
              className={`cursor-pointer rounded-lg border px-1.5 py-0.5 ${code === c ? 'border-accent-ink font-semibold' : 'border-slate-300'}`}>
              {c ? c.toUpperCase() : t.mainText}
              {c && translations[c] && <span aria-label={t.translated} className="ml-0.5 text-accent-ink">•</span>}
            </button>
          ))}
        </div>
      </div>
      <input id={id} className="input font-normal" maxLength={80} lang={code || undefined} value={code ? translations[code] ?? '' : value}
        placeholder={code ? value || placeholder : placeholder}
        onChange={(e) => onChange(code ? { translations: { ...translations, [code]: e.target.value } } : { name: e.target.value })} />
    </div>
  )
}
