import { useCallback, useEffect, useState } from 'react'
import { request } from './api'
import { languages, type Language } from './i18n'
import { Login } from './Login'
import { AdminView, PublicView } from './Page'
import { passwordMayTravel } from './rules'

type Session = { needsSetup: boolean; loggedIn: boolean; canLogin: boolean; version: string }

function savedLanguage(): Language {
  const saved = localStorage.getItem('viy.language')
  return saved && saved in languages ? (saved as Language) : 'en'
}

export function App() {
  const [language, setLanguage] = useState(savedLanguage)
  const [session, setSession] = useState<Session>()
  const [signingIn, setSigningIn] = useState(false)
  const t = languages[language]

  useEffect(() => {
    localStorage.setItem('viy.language', language)
    document.documentElement.lang = language
  }, [language])

  const refresh = useCallback(() => {
    request<Session>('GET', '/api/state')
      .then((s) => {
        setSession(s)
        if (s.loggedIn) setSigningIn(false)
      })
      // The public view reports an unreachable server itself; just keep asking.
      .catch(() => setTimeout(refresh, 3000))
  }, [])
  useEffect(refresh, [refresh])

  const lost = useCallback(() => {
    setSession(undefined)
    refresh()
  }, [refresh])

  async function logout() {
    await request('POST', '/api/logout').catch(() => {})
    lost()
  }

  return (
    <div className="mx-auto max-w-3xl px-4 py-6">
      <header className="mb-8 flex flex-wrap items-center gap-3">
        <span className="text-2xl font-bold">Viy</span>
        <span className="flex-1" />
        <select aria-label={t.language} className="rounded-md border border-slate-300 px-2 py-1 text-sm"
          value={language} onChange={(e) => setLanguage(e.target.value as Language)}>
          <option value="en">English</option>
          <option value="uk">Українська</option>
          <option value="ru">Русский</option>
        </select>
        {session?.loggedIn && <button className="button-quiet" onClick={logout}>{t.logout}</button>}
        {session && !session.loggedIn && (
          <button className="button-quiet" onClick={() => setSigningIn(!signingIn)}>{signingIn ? t.back : t.login}</button>
        )}
      </header>
      <main>
        {session?.loggedIn ? (
          <AdminView language={language} onSessionLost={lost} />
        ) : session && signingIn ? (
          <Login key={String(session.needsSetup)} t={t} register={session.needsSetup} canLogin={session.canLogin && passwordMayTravel(location)} onDone={refresh} />
        ) : session?.needsSetup ? null : (
          <PublicView language={language} />
        )}
      </main>
      {/* AGPL-3.0: whoever uses Viy over a network is offered its source. */}
      <footer className="mt-10 flex flex-wrap gap-3 text-xs text-slate-500">
        <a className="underline" href="https://github.com/Vide0Master/viy" target="_blank" rel="noreferrer">{t.source}</a>
        {session && <span className="break-all">Viy {session.version}</span>}
      </footer>
    </div>
  )
}
