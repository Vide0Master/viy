import { useState } from 'react'
import { errorCode, request, type ErrorCode } from './api'
import { languages, type Language } from './i18n'
import { buildOf, compareUrl, parseNotes, readComparison, type Build, type Comparison } from './rules'
import { Button } from './Controls'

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

type Failure = 'unknownCommit' | 'limit' | 'failed'

// Only on the button: the browser asks GitHub, the aggregator never does.
function Check({ language, build }: { language: Language; build: Build }) {
  const t = languages[language].versions
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<Comparison | Failure>()

  async function check() {
    setBusy(true)
    setResult(undefined)
    try {
      const res = await fetch(compareUrl(build), { referrerPolicy: 'no-referrer', signal: AbortSignal.timeout(15000) })
      if (res.ok) setResult(readComparison(await res.json()))
      else setResult(res.status === 404 ? 'unknownCommit' : res.status === 403 || res.status === 429 ? 'limit' : 'failed')
    } catch {
      setResult('failed')
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <Button className="self-start" disabled={busy} onClick={() => void check()}>{busy ? t.checking : t.check}</Button>
      {typeof result === 'string' && <p role="alert" className="text-orange-700">{t[result]}.</p>}
      {typeof result === 'object' && (
        <div role="status" className="flex flex-col gap-2">
          {result.behind > 0 && <p className="text-orange-700">{t.diverged}: {result.behind}.</p>}
          {result.ahead === 0 ? (
            <p>{t.upToDate} {build.branch}.</p>
          ) : (
            <>
              <p className="font-semibold break-words">{t.available} {build.branch}: {result.ahead}</p>
              <ul className="list-disc pl-5 text-sm break-words">
                {result.subjects.map((s, i) => <li key={i}>{s}</li>)}
              </ul>
              <p className="text-sm">{t.how}: <code>sh scripts/update.sh</code></p>
            </>
          )}
          {result.url && <a className="self-start text-sm underline" href={result.url} target="_blank" rel="noreferrer">{t.compare}</a>}
        </div>
      )}
    </>
  )
}

export function VersionSection({ language, version }: { language: Language; version: string }) {
  const t = languages[language]
  const v = t.versions
  const build = buildOf(version)
  const [error, setError] = useState<ErrorCode>()
  const [history, setHistory] = useState<string>()

  function openHistory(open: boolean) {
    if (!open || history !== undefined) return
    setError(undefined)
    request<{ text: string }>('GET', '/api/changelog')
      .then(({ text }) => setHistory(text))
      .catch((err) => setError(errorCode(err)))
  }

  return (
    <section className="flex flex-col gap-3">
      <h3 className="text-base font-semibold">{v.title}</h3>
      <p className="break-all">Viy {version}</p>
      {build ? <Check language={language} build={build} /> : <p className="text-sm text-slate-500">{v.localHint}.</p>}
      <details onToggle={(e) => openHistory(e.currentTarget.open)}>
        <summary className="cursor-pointer">{v.history}</summary>
        {error && <p role="alert" className="text-red-700">{t.errors[error]}</p>}
        {history === '' && <p className="text-sm text-slate-500">{v.noHistory}.</p>}
        {history && <Notes text={history} />}
      </details>
    </section>
  )
}
