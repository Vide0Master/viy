import { useCallback, useEffect, useState } from 'react'
import { Link, Navigate, Route, Routes, useLocation } from 'react-router'
import { request } from './api'
import { languages, type Language } from './i18n'
import { Login } from './Login'
import { AdminView, PublicView } from './Page'
import { passwordMayTravel, screen } from './rules'

type Session = { needsSetup: boolean; loggedIn: boolean; canLogin: boolean; version: string }

function savedLanguage(): Language {
  const saved = localStorage.getItem('viy.language')
  return saved && saved in languages ? (saved as Language) : 'en'
}

export function App() {
  const [language, setLanguage] = useState(savedLanguage)
  const [session, setSession] = useState<Session>()
  const atAdmin = /^\/admin\/?$/i.test(useLocation().pathname)
  const t = languages[language]

  useEffect(() => {
    localStorage.setItem('viy.language', language)
    document.documentElement.lang = language
  }, [language])

  const refresh = useCallback(() => {
    request<Session>('GET', '/api/state')
      .then(setSession)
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

  function view(at: '/' | '/admin') {
    switch (screen(at, session)) {
      case 'public':
        return <PublicView language={language} />
      case 'toAdmin':
        return <Navigate to="/admin" replace />
      case 'wait':
        return <p>{t.loading}</p>
      case 'login':
        return <Login key={String(session!.needsSetup)} t={t} register={session!.needsSetup} canLogin={session!.canLogin && passwordMayTravel(location)} onDone={refresh} />
      case 'admin':
        return <AdminView language={language} onSessionLost={lost} />
    }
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
        {!atAdmin && session?.loggedIn && <Link className="button-quiet" to="/admin">{t.admin}</Link>}
        {/* Before registration "/" only leads back here. */}
        {atAdmin && session && !session.needsSetup && <Link className="button-quiet" to="/">{t.publicPage}</Link>}
        {atAdmin && session?.loggedIn && <button className="button-quiet" onClick={logout}>{t.logout}</button>}
      </header>
      <main>
        <Routes>
          <Route path="/" element={view('/')} />
          <Route path="/admin" element={view('/admin')} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
      {/* AGPL-3.0: whoever uses Viy over a network is offered its source. */}
      <footer className="mt-10 flex flex-wrap gap-3 text-xs text-slate-500">
        <a className="underline" href="https://github.com/Vide0Master/viy" target="_blank" rel="noreferrer">{t.source}</a>
        {session && <span className="break-all">Viy {session.version}</span>}
      </footer>
    </div>
  )
}
