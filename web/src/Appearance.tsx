import { useState, type FormEvent } from 'react'
import { errorCode, imageUrl, request, type Appearance, type ErrorCode } from './api'
import { languages, type Language } from './i18n'
import { ImageField } from './ImageField'
import { darkPage, themeColors } from './rules'

type Props = { language: Language; look: Appearance; onSaved: () => Promise<void> }

/** The name, colour and pictures everyone sees. */
export function AppearanceSection({ language, look, onSaved }: Props) {
  const t = languages[language]
  const a = t.appearance
  const [draft, setDraft] = useState({ title: look.title, accent: look.accent, hideTitle: look.hideTitle })
  const [saved, setSaved] = useState(false)
  const [error, setError] = useState<ErrorCode>()
  const set = (change: Partial<typeof draft>) => {
    setSaved(false)
    setError(undefined)
    setDraft((d) => ({ ...d, ...change }))
  }

  async function save(e: FormEvent) {
    e.preventDefault()
    try {
      await request('PUT', '/api/appearance', draft)
      await onSaved()
      setSaved(true)
    } catch (err) {
      setError(errorCode(err))
    }
  }

  const images = look.images ?? {}
  const field = { language, onSaved }

  return (
    <section className="flex flex-col gap-4">
      <h2 className="text-lg font-semibold">{t.tabs.appearance}</h2>
      <form onSubmit={save} noValidate className="flex flex-col gap-3 text-sm">
        <label className="flex flex-col gap-1">
          {a.title}
          <input className="input" maxLength={80} placeholder="Viy" value={draft.title} onChange={(e) => set({ title: e.target.value })} />
        </label>
        <label className="flex items-center gap-2">
          <input type="checkbox" checked={draft.hideTitle} onChange={(e) => set({ hideTitle: e.target.checked })} />
          {a.hideTitle}
        </label>
        <div className="flex flex-wrap items-center gap-3">
          <label className="flex items-center gap-2">
            {a.accent}
            <input type="color" className="h-10 w-20 cursor-pointer" value={themeColors(draft.accent, false).accent} onChange={(e) => set({ accent: e.target.value })} />
          </label>
          {draft.accent && <button type="button" className="button-quiet" onClick={() => set({ accent: '' })}>{a.defaultAccent}</button>}
        </div>
        <div className="grid gap-3 sm:grid-cols-2">
          {[false, true].map((dark) => {
            const c = themeColors(draft.accent, dark)
            const kind = dark && images.logoDark ? 'logoDark' : 'logo'
            const logo = images[kind]
            return (
              <figure key={String(dark)} className="flex min-w-0 flex-col gap-2 rounded-xl border border-slate-300 p-3"
                style={{ background: dark ? darkPage : '#ffffff', color: dark ? '#e2e8f0' : '#1e293b' }}>
                <figcaption className="text-xs opacity-70">{dark ? t.themes.dark : t.themes.light}</figcaption>
                <div className="flex min-w-0 items-center gap-2">
                  {logo && <img src={imageUrl(kind, logo)} alt="" className="h-8 max-w-32 object-contain" />}
                  {!(draft.hideTitle && logo) && <span className="min-w-0 text-lg font-bold break-words">{draft.title || 'Viy'}</span>}
                </div>
                <div className="flex flex-wrap items-center gap-3">
                  <span className="rounded-xl px-3 py-1.5 font-medium" style={{ background: c.accent, color: c.on }}>{t.save}</span>
                  <span className="underline" style={{ color: c.ink }}>{a.link}</span>
                </div>
              </figure>
            )
          })}
        </div>
        {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}
        <div className="flex flex-wrap items-center gap-3">
          <button className="button">{t.save}</button>
          {saved && <span role="status" className="text-green-700">{a.saved}</span>}
        </div>
      </form>
      <ImageField {...field} kind="logo" label={a.logo} version={images.logo} aspects={[1, 3]} longest={1024} />
      <ImageField {...field} kind="logoDark" label={a.logoDark} version={images.logoDark} aspects={[1, 3]} longest={1024} />
      <ImageField {...field} kind="banner" label={a.banner} version={images.banner} aspects={[4]} longest={2560} />
    </section>
  )
}
