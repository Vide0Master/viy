// Decisions of the page worth testing on their own; type imports only, so Node can run this file.
import type { Status } from './api'

// A new status is checked first, so it starts with an unfinished condition: the
// server refuses to save it until the admin says when it applies.
export const newStatus: Status =
  { id: 0, name: '', icon: 'info', color: '#6b7280', effect: 'degraded', condition: { kind: 'code', count: 1 } }

// Named, so that in a group Telegram's privacy mode cannot keep it from the bot.
export const bindCommand = (bot: string, code: string) => `/bind@${bot} ${code}`

export function passwordMayTravel({ protocol, hostname }: { protocol: string; hostname: string }) {
  return protocol === 'https:' || hostname === 'localhost' || hostname === '[::1]' || /^127(\.\d{1,3}){3}$/.test(hostname)
}
