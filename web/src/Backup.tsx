import { useState } from 'react'
import { ApiError, errorCode, request } from './api'
import { FileDialog } from './FileDialog'
import { Actions } from './Modal'
import { languages, type Language } from './i18n'

/** The configuration as a file, out and back in. */
export function BackupSection({ language, onRestored }: { language: Language; onRestored: () => void }) {
  const t = languages[language]
  const b = t.backup
  const [open, setOpen] = useState(false)
  const [chosen, setChosen] = useState<File>()
  const [result, setResult] = useState<string>()
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)

  function drop() {
    setChosen(undefined)
    setOpen(false)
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
      <h3 className="text-base font-semibold">{b.title}</h3>
      <p className="text-sm text-slate-500">{b.intro}</p>
      <a className="button-quiet self-start" href="/api/config/export" download>{b.download}</a>
      <p className="text-sm">{b.restore}</p>
      <button type="button" className="button-quiet self-start" onClick={() => { setResult(undefined); setError(undefined); setOpen(true) }}>{b.choose}</button>
      <FileDialog t={t} title={b.choose} hint={t.files.drop} or={t.files.or} accept=".json,application/json"
        open={open} onClose={() => { if (!busy) drop() }}
        footer={chosen && (
          <Actions error={error}>
            <button type="button" className="button-quiet" disabled={busy} onClick={() => setChosen(undefined)}>{t.cancel}</button>
            <button type="button" className="button-danger" disabled={busy} onClick={() => void restore(chosen)}>{b.yes}</button>
          </Actions>
        )} onFile={(f) => { if (!busy) setChosen(f) }}>
        {chosen && (
          <>
            <strong className="break-all">{chosen.name}</strong>
            <p>{b.ask}</p>
          </>
        )}
      </FileDialog>
      {result && <p role="status" className="text-sm text-green-700">{result}</p>}
      {error && <p role="alert" className="text-sm break-words text-red-700">{error}</p>}
    </section>
  )
}
