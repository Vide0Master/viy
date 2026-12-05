import { useCallback, useEffect, useState } from 'react'
import { errorCode, request, type ErrorCode, type Updates } from './api'
import { languages, type Language } from './i18n'
import { parseNotes } from './rules'

export function useUpdates() {
  const [view, set] = useState<Updates>()
  const reload = useCallback(() => {
    // A lost session or server is reported by the rest of the page.
    request<Updates>('GET', '/api/updates').then(set).catch(() => {})
  }, [])
  useEffect(() => {
    reload()
    const timer = setInterval(reload, 60000)
    return () => clearInterval(timer)
  }, [reload])
  return { view, set, reload }
}

type Versions = ReturnType<typeof useUpdates>

function Notes({ text }: { text: string }) {
  return (
    <div className="flex flex-col gap-1 text-sm break-words">
      {parseNotes(text).map((block, i) => {
        const line = block.parts.map((p, j) => (p.bold ? <strong key={j}>{p.text}</strong> : <span key={j}>{p.text}</span>))
        if (block.kind === 'heading') return <p key={i} className="mt-2 font-semibold">{line}</p>
        if (block.kind === 'item') return <p key={i} className="flex gap-2"><span aria-hidden="true">•</span><span className="min-w-0">{line}</span></p>
        return <p key={i}>{line}</p>
      })}
    </div>
  )
}

export function UpdateNotice({ language, view }: { language: Language; view?: Updates }) {
  const t = languages[language].versions
  if (!view?.latest) return null
  return (
    <section className="rounded-md border border-blue-300 bg-blue-50 px-4 py-3">
      <p className="font-semibold">{t.available} {view.latest}</p>
      <details>
        <summary className="cursor-pointer text-sm">{t.whatChanged}</summary>
        {view.releases.map((r) => (
          <article key={r.version} className="mt-3">
            {/* Release notes of this project open with their version already. */}
            {!r.notes.startsWith(`## ${r.version}`) && <h3 className="font-semibold">{r.version}</h3>}
            <Notes text={r.notes} />
            {r.url && <a className="text-sm underline" href={r.url} target="_blank" rel="noreferrer">{t.onGitHub}</a>}
          </article>
        ))}
      </details>
    </section>
  )
}

export function VersionSection({ language, versions }: { language: Language; versions: Versions }) {
  const t = languages[language]
  const v = t.versions
  const { view, set, reload } = versions
  const [error, setError] = useState<ErrorCode>()
  const [busy, setBusy] = useState(false)
  const [history, setHistory] = useState<string>()

  async function act(action: () => Promise<void>) {
    setError(undefined)
    setBusy(true)
    try {
      await action()
    } catch (err) {
      setError(errorCode(err))
      reload()
    } finally {
      setBusy(false)
    }
  }
  const check = () => act(async () => set(await request<Updates>('POST', '/api/updates/check')))
  const turn = (enabled: boolean) =>
    act(async () => {
      set(await request<Updates>('PUT', '/api/updates', { enabled }))
      if (enabled) set(await request<Updates>('POST', '/api/updates/check'))
    })
  function openHistory(open: boolean) {
    if (open && history === undefined)
      void act(async () => setHistory((await request<{ text: string }>('GET', '/api/updates/changelog')).text))
  }

  if (!view) return null
  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-lg font-semibold">{v.title}</h2>
      {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}
      <p className="break-all">Viy {view.installed} <span className="text-sm text-slate-500">({v.channels[view.channel || 'local']})</span></p>

      {view.channel === '' ? (
        <p className="text-sm text-slate-500">{v.localHint}</p>
      ) : (
        <>
          <label className="flex items-center gap-2">
            <input type="checkbox" checked={view.enabled} disabled={busy} onChange={(e) => void turn(e.target.checked)} />
            <span>{v.checks}</span>
          </label>
          {view.enabled && (
            <>
              {view.error && (
                <p role="alert" className="rounded-md border border-orange-300 bg-orange-50 px-4 py-2 break-words">
                  {view.error === 'not_found' ? v.notFound : `${v.failed}: ${view.error}`}
                </p>
              )}
              {view.checkedAt && (
                <p className="text-sm text-slate-500">
                  {v.checkedAt}: {new Date(view.checkedAt).toLocaleString(language)}.{!view.error && !view.latest && ` ${v.upToDate}`}
                </p>
              )}
              <button className="button-quiet self-start" disabled={busy} onClick={() => void check()}>{v.checkNow}</button>
            </>
          )}
        </>
      )}

      <details onToggle={(e) => openHistory(e.currentTarget.open)}>
        <summary className="cursor-pointer">{v.history}</summary>
        {history === '' && <p className="text-sm text-slate-500">{v.noHistory}</p>}
        {history && <Notes text={history} />}
      </details>
    </section>
  )
}
