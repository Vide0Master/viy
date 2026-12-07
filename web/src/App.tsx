import { useCallback, useEffect, useState } from 'react'
import { Link, Navigate, Route, Routes, useLocation } from 'react-router'
import { imageUrl, request, type Appearance } from './api'
import { EventsPage, ServicePage } from './History'
import { languages, type Language } from './i18n'
import { Login } from './Login'
import { AdminView, PublicView } from './Page'
import { NewPassword } from './Reset'
import { passwordMayTravel, screen } from './rules'
import { themes, useTheme, type Theme } from './theme'

type Session = { needsSetup: boolean; loggedIn: boolean; canLogin: boolean; canReset: boolean; version: string }

function savedLanguage(): Language {
  const saved = localStorage.getItem('viy.language')
  return saved && saved in languages ? (saved as Language) : 'en'
}

export function App() {
  const [language, setLanguage] = useState(savedLanguage)
  const [session, setSession] = useState<Session>()
  const atAdmin = /^\/admin(\/|$)/i.test(useLocation().pathname)
  const t = languages[language]
  const [look, setLook] = useState<Appearance>()
  const [theme, setTheme] = useTheme(look?.accent)
  const title = look?.title || 'Viy'
  const logo = look?.images?.logo
  const logoDark = look?.images?.logoDark
  const banner = look?.images?.banner

  // Without an answer the page keeps Viy's own look.
  const loadLook = useCallback(() => request<Appearance>('GET', '/api/appearance').then(setLook).catch(() => {}), [])
  useEffect(() => { void loadLook() }, [loadLook])
  useEffect(() => {
    if (!look) return
    document.title = title
    let icon = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
    if (!logo) return icon?.remove()
    if (!icon) icon = document.head.appendChild(Object.assign(document.createElement('link'), { rel: 'icon' }))
    icon.href = imageUrl('logo', logo)
  }, [look, title, logo])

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
        return <Login key={String(session!.needsSetup)} t={t} language={language} register={session!.needsSetup} canReset={session!.canReset}
          canLogin={session!.canLogin && passwordMayTravel(location)} onDone={refresh} />
      case 'admin':
        return <AdminView language={language} version={session!.version} onSessionLost={lost} look={look} onLookSaved={loadLook} />
    }
  }

  return (
    <div className={`mx-auto px-4 py-6 ${atAdmin && session?.loggedIn ? 'max-w-5xl' : 'max-w-3xl'}`}>
      <header className="mb-8 flex flex-wrap items-center gap-3">
        {logo && <img src={imageUrl('logo', logo)} alt={look!.hideTitle ? title : ''} className={`h-10 max-w-48 object-contain ${logoDark ? 'only-light' : ''}`} />}
        {logo && logoDark && <img src={imageUrl('logoDark', logoDark)} alt={look!.hideTitle ? title : ''} className="only-dark h-10 max-w-48 object-contain" />}
        {!(look?.hideTitle && logo) && <span className="min-w-0 text-2xl font-bold break-words">{title}</span>}
        <span className="flex-1" />
        <select aria-label={t.theme} className="rounded-md border border-slate-300 px-2 py-1 text-sm" value={theme} onChange={(e) => setTheme(e.target.value as Theme)}>
          {themes.map((x) => <option key={x} value={x}>{t.themes[x]}</option>)}
        </select>
        <select aria-label={t.language} className="rounded-md border border-slate-300 px-2 py-1 text-sm"
          value={language} onChange={(e) => setLanguage(e.target.value as Language)}>
          <option value="en">English</option>
          <option value="uk">Українська</option>
          <option value="ru">Русский</option>
        </select>
      </header>
      {banner && !atAdmin && <img src={imageUrl('banner', banner)} alt="" className="mb-6 aspect-4/1 w-full rounded-md object-cover" />}
      <main>
        <Routes>
          <Route path="/" element={view('/')} />
          <Route path="/services/:id" element={<ServicePage language={language} />} />
          <Route path="/events" element={<EventsPage language={language} />} />
          <Route path="/admin/reset" element={session ? <NewPassword t={t} canLogin={session.canLogin && passwordMayTravel(location)} onDone={refresh} /> : <p>{t.loading}</p>} />
          <Route path="/admin/:tab?/:item?" element={view('/admin')} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
      {/* AGPL-3.0: whoever uses Viy over a network is offered its source. */}
      <footer className="mt-10 flex flex-wrap gap-3 text-xs text-slate-500">
        <a className="underline" href="https://github.com/Vide0Master/viy" target="_blank" rel="noreferrer">{t.source}</a>
        {session && <span className="break-all">Viy {session.version}</span>}
        <span className="flex-1" />
        {/* Deliberately quiet. "/" reads the same to everybody; before registration it only leads back to "/admin". */}
        {!atAdmin && <Link className="underline" to="/admin">{t.login}</Link>}
        {atAdmin && session && !session.needsSetup && <Link className="underline" to="/">{t.publicPage}</Link>}
        {atAdmin && session?.loggedIn && <button className="cursor-pointer underline" onClick={logout}>{t.logout}</button>}
      </footer>
    </div>
  )
}
