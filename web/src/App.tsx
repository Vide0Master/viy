import { useCallback, useEffect, useState } from 'react'
import { Agents } from './Agents'
import { request } from './api'
import { languages, type Language } from './i18n'
import { Login } from './Login'

type Screen = 'loading' | 'unreachable' | 'register' | 'login' | 'agents'

function savedLanguage(): Language {
  const saved = localStorage.getItem('viy.language')
  return saved && saved in languages ? (saved as Language) : 'en'
}

export function App() {
  const [language, setLanguage] = useState(savedLanguage)
  const [screen, setScreen] = useState<Screen>('loading')
  const t = languages[language]

  useEffect(() => {
    localStorage.setItem('viy.language', language)
    document.documentElement.lang = language
  }, [language])

  const refresh = useCallback(() => {
    request<{ needsSetup: boolean; loggedIn: boolean }>('GET', '/api/state')
      .then((s) => setScreen(s.needsSetup ? 'register' : s.loggedIn ? 'agents' : 'login'))
      .catch(() => {
        setScreen('unreachable')
        setTimeout(refresh, 3000)
      })
  }, [])
  useEffect(refresh, [refresh])

  const lost = useCallback(() => {
    setScreen('loading')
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
        {screen === 'agents' && <button className="button-quiet" onClick={logout}>{t.logout}</button>}
      </header>
      <main>
        {screen === 'loading' && <p>{t.loading}</p>}
        {screen === 'unreachable' && <p role="alert">{t.errors.network}</p>}
        {(screen === 'register' || screen === 'login') && (
          <Login key={screen} t={t} register={screen === 'register'} onDone={refresh} />
        )}
        {screen === 'agents' && <Agents t={t} locale={language} onSessionLost={lost} />}
      </main>
    </div>
  )
}
