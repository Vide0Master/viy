import { useRef, useState } from 'react'
import { ApiError, errorCode, request } from './api'
import { languages, type Language } from './i18n'

/** The configuration as a file, out and back in. */
export function BackupSection({ language, onRestored }: { language: Language; onRestored: () => void }) {
  const t = languages[language]
  const b = t.backup
  const input = useRef<HTMLInputElement>(null)
  const [chosen, setChosen] = useState<File>()
  const [result, setResult] = useState<string>()
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)

  function drop() {
    setChosen(undefined)
    input.current!.value = ''
  }

  async function restore(file: File) {
    setBusy(true)
    setError(undefined)
    try {
      let config: unknown
      try {
        config = JSON.parse(await file.text())
      } catch {
        setError(b.unreadable)
        return
      }
      const { missingAgents } = await request<{ missingAgents: string[] }>('POST', '/api/config/import', config, 60000)
      setResult(missingAgents.length ? `${b.done}. ${b.missing}: ${missingAgents.join(', ')}` : b.done)
      onRestored()
    } catch (err) {
      setError(err instanceof ApiError && err.code === 'invalid' ? `${b.refused}: ${err.field}` : t.errors[errorCode(err)])
    } finally {
      setBusy(false)
      drop()
    }
  }

  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-lg font-semibold">{b.title}</h2>
      <p className="text-sm text-slate-500">{b.intro}</p>
      <a className="button-quiet self-start" href="/api/config/export" download>{b.download}</a>
      <label className="flex flex-col gap-1 text-sm">
        {b.restore}
        <input ref={input} type="file" accept=".json,application/json" disabled={busy}
          onChange={(e) => { setResult(undefined); setError(undefined); setChosen(e.target.files?.[0]) }} />
      </label>
      {chosen && (
        <div className="flex flex-wrap items-center gap-2">
          <span className="basis-full text-sm">{b.ask}</span>
          <button className="button-danger" disabled={busy} onClick={() => void restore(chosen)}>{b.yes}</button>
          <button className="button-quiet" disabled={busy} onClick={drop}>{t.cancel}</button>
        </div>
      )}
      {result && <p role="status" className="text-sm text-green-700">{result}</p>}
      {error && <p role="alert" className="text-sm break-words text-red-700">{error}</p>}
    </section>
  )
}
