// Decisions of the page worth testing on their own; type imports only, so Node can run this file.
import type { Status } from './api'

// A new status is checked first, so it starts with an unfinished condition: the
// server refuses to save it until the admin says when it applies.
export const newStatus: Status =
  { id: 0, name: '', icon: 'info', color: '#6b7280', effect: 'degraded', condition: { kind: 'code', count: 1 } }

// Named, so that in a group Telegram's privacy mode cannot keep it from the bot.
export const bindCommand = (bot: string, code: string) => `/bind@${bot} ${code}`

export type Block = { kind: 'heading' | 'item' | 'text'; parts: { bold: boolean; text: string }[] }

// Release notes come from outside: headings, items and bold are all that is understood.
export function parseNotes(text: string): Block[] {
  return text.split('\n').map((l) => l.trimEnd()).filter(Boolean).map((line) => {
    const marker = /^(#{1,6}|-) /.exec(line)?.[0] ?? ''
    const kind: Block['kind'] = marker === '' ? 'text' : marker === '- ' ? 'item' : 'heading'
    // Odd pieces sat between a pair of "**"; an unpaired one stays as it is.
    const pieces = line.slice(marker.length).split(/\*\*(.+?)\*\*/)
    return { kind, parts: pieces.map((text, i) => ({ bold: i % 2 === 1, text })).filter((p) => p.text) }
  })
}

// An agent that never connected has no version to compare.
export const differs = (agent: string, aggregator: string) => agent !== '' && agent !== aggregator

// "/" shows what a guest sees to everybody; signing in and managing happen at "/admin".
export function screen(at: '/' | '/admin', session?: { loggedIn: boolean; needsSetup: boolean }) {
  if (at === '/') return session?.needsSetup && !session.loggedIn ? 'toAdmin' : 'public'
  if (!session) return 'wait'
  return session.loggedIn ? 'admin' : 'login'
}

export function passwordMayTravel({ protocol, hostname }: { protocol: string; hostname: string }) {
  return protocol === 'https:' || hostname === 'localhost' || hostname === '[::1]' || /^127(\.\d{1,3}){3}$/.test(hostname)
}
