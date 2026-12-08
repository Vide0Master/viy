import { IconLayoutDashboard, IconShield, IconSunMoon, IconWorld, type Icon } from '@tabler/icons-react'
import { useCallback, useEffect, useLayoutEffect, useState } from 'react'
import { Link, Navigate, Route, Routes, useLocation } from 'react-router'
import { imageUrl, request, type Appearance } from './api'
import { Privacy, Subscription } from './Follow'
import { EventsPage, ServicePage } from './History'
import { languages, type Language } from './i18n'
import { Login } from './Login'
import { AdminView, PublicView } from './Page'
import { NewPassword } from './Reset'
import { passwordMayTravel, screen } from './rules'
import { themes, useTheme, type Theme } from './theme'
import { turn } from './transitions'

type Session = { needsSetup: boolean; loggedIn: boolean; canLogin: boolean; canReset: boolean; version: string }

function savedLanguage(): Language {
  const saved = localStorage.getItem('viy.language')
  return saved && saved in languages ? (saved as Language) : 'en'
}

const round = 'grid size-10 sm:size-11 flex-none place-items-center rounded-full bg-slate-500/10 transition hover:bg-slate-500/20'

// A round button with the system's own menu: the select lies over the icon, unseen.
function Picker({ icon: Shape, label, value, options, onChange }:
  { icon: Icon; label: string; value: string; options: (readonly [string, string])[]; onChange: (value: string) => void }) {
  return (
    <span title={label} className={`relative focus-within:outline-2 focus-within:outline-accent-ink ${round}`}>
      <Shape aria-hidden="true" className="size-5" />
      <select aria-label={label} className="absolute inset-0 size-full cursor-pointer appearance-none overflow-hidden p-0 opacity-0" value={value} onChange={(e) => onChange(e.target.value)}>
        {options.map(([v, text]) => <option key={v} value={v} className="bg-card text-slate-800">{text}</option>)}
      </select>
    </span>
  )
}

export function App() {
  const [language, setLanguage] = useState(savedLanguage)
  const [session, setSession] = useState<Session>()
  // The page on screen follows the address, so that the change between them can be animated.
  const address = useLocation()
  const [shown, setShown] = useState(address)
  useLayoutEffect(() => {
    if (address !== shown) turn(shown.pathname, address.pathname, () => setShown(address))
  }, [address]) // eslint-disable-line react-hooks/exhaustive-deps
  const atAdmin = /^\/admin(\/|$)/i.test(shown.pathname)
  const t = languages[language]
  const [look, setLook] = useState<Appearance>()
  const [theme, setTheme] = useTheme(look?.accent)
  const title = look?.title || 'Viy'
  const logo = look?.images?.logo
  const logoDark = look?.images?.logoDark
  const banner = look?.images?.banner

  // At the top the header lies on the page itself; it turns to glass once something passes under it.
  const [scrolled, setScrolled] = useState(false)
  useEffect(() => {
    const check = () => setScrolled(window.scrollY > 8)
    check()
    addEventListener('scroll', check, { passive: true })
    return () => removeEventListener('scroll', check)
  }, [])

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
        return <p data-loading>{t.loading}</p>
      case 'login':
        return <Login key={String(session!.needsSetup)} t={t} language={language} register={session!.needsSetup} canReset={session!.canReset}
          canLogin={session!.canLogin && passwordMayTravel(location)} onDone={refresh} />
      case 'admin':
        return <AdminView language={language} version={session!.version} onSessionLost={lost} look={look} onLookSaved={loadLook} />
    }
  }

  return (
    <div className={`mx-auto px-4 py-6 ${atAdmin && session?.loggedIn ? 'max-w-6xl' : 'max-w-4xl'}`}>
      <header className={`sticky top-3 z-20 mb-6 flex min-h-15 items-center gap-2 sm:gap-3 rounded-2xl py-2 pr-2 pl-3 transition ${scrolled ? 'glass' : ''}`}>
        {logo && <img src={imageUrl('logo', logo)} alt={look!.hideTitle ? title : ''} className={`h-10 max-w-48 min-w-0 rounded-[10px] object-contain ${logoDark ? 'only-light' : ''}`} />}
        {logo && logoDark && <img src={imageUrl('logoDark', logoDark)} alt={look!.hideTitle ? title : ''} className="only-dark h-10 max-w-48 min-w-0 rounded-[10px] object-contain" />}
        {!(look?.hideTitle && logo) && <span className="min-w-0 text-lg leading-tight font-bold break-words sm:text-xl">{title}</span>}
        <span className="flex-1" />
        {/* Only the administrator gets it: across to the panel, and back. */}
        {session?.loggedIn && (
          <Link className={round} to={atAdmin ? '/' : '/admin'} title={atAdmin ? t.publicPage : t.adminPanel} aria-label={atAdmin ? t.publicPage : t.adminPanel}>
            {atAdmin ? <IconLayoutDashboard aria-hidden="true" className="size-5" /> : <IconShield aria-hidden="true" className="size-5" />}
          </Link>
        )}
        <Picker icon={IconSunMoon} label={t.theme} value={theme} onChange={(v) => setTheme(v as Theme)} options={themes.map((x) => [x, t.themes[x]])} />
        <Picker icon={IconWorld} label={t.language} value={language} onChange={(v) => setLanguage(v as Language)}
          options={[['en', 'English'], ['uk', 'Українська'], ['ru', 'Русский']]} />
      </header>
      {banner && !atAdmin && <img src={imageUrl('banner', banner)} alt="" className="mb-6 aspect-4/1 w-full rounded-3xl object-cover shadow-sm" />}
      <main>
        <Routes location={shown}>
          <Route path="/" element={view('/')} />
          <Route path="/services/:id" element={<ServicePage language={language} />} />
          <Route path="/subscription" element={<Subscription language={language} />} />
          <Route path="/privacy" element={<Privacy language={language} />} />
          <Route path="/events" element={<EventsPage language={language} />} />
          <Route path="/admin/reset" element={session ? <NewPassword t={t} canLogin={session.canLogin && passwordMayTravel(location)} onDone={refresh} /> : <p>{t.loading}</p>} />
          <Route path="/admin/:tab?/:item?" element={view('/admin')} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
      {/* AGPL-3.0: whoever uses Viy over a network is offered its source. */}
      <footer className="mt-10 flex flex-wrap gap-3 text-xs text-slate-500">
        <a className="underline" href="https://github.com/Vide0Master/viy" target="_blank" rel="noreferrer">{t.source}</a>
        <Link className="underline" to="/privacy">{t.privacy.link}</Link>
        {session && <span className="break-all">Viy {session.version}</span>}
        <span className="flex-1" />
        {/* Deliberately quiet. "/" reads the same to everybody; before registration it only leads back to "/admin". */}
        {!atAdmin && !session?.loggedIn && <Link className="underline" to="/admin">{t.login}</Link>}
        {atAdmin && session && !session.needsSetup && !session.loggedIn && <Link className="underline" to="/">{t.publicPage}</Link>}
        {atAdmin && session?.loggedIn && <button className="cursor-pointer underline" onClick={logout}>{t.logout}</button>}
      </footer>
    </div>
  )
}
