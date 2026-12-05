import type { StatusLook } from './api'
import { languages, type Language, type Strings } from './i18n'

// 24×24 outlines; the names are the set the server accepts.
export const icons: Record<string, string> = {
  check: 'M4 12.5l5 5L20 6.5',
  cross: 'M6 6l12 12M18 6L6 18',
  warning: 'M12 3L2 20h20L12 3zM12 10v4M12 17.5v.01',
  question: 'M9 9a3 3 0 1 1 4.5 2.6c-.9.5-1.5 1.2-1.5 2.4M12 18v.01',
  clock: 'M12 3a9 9 0 1 0 0 18a9 9 0 0 0 0-18zM12 7v5l3 2',
  lock: 'M6 11h12v9H6zM8.5 11V8a3.5 3.5 0 0 1 7 0v3',
  fire: 'M12 3c1 4 6 5 6 11a6 6 0 0 1-12 0c0-2 1-3.5 2-4.5c0 2 1 2.5 2 2.5c0-3 0-6 2-9z',
  wrench: 'M15 4a5 5 0 0 0-5 6.5L4 16.5V20h3.5l6-6A5 5 0 0 0 20 8l-3 3l-4-4l3-3z',
  pause: 'M9 5v14M15 5v14',
  info: 'M12 3a9 9 0 1 0 0 18a9 9 0 0 0 0-18zM12 11v6M12 7.5v.01',
}

/** Announced work stands in the place of a status; in events its ID is -1. */
export const maintenanceLook: StatusLook = { id: -1, builtin: 'maintenance', name: '', icon: 'wrench', color: '#2a78d6' }

export function statusName(status: StatusLook, language: Language, t: Strings = languages[language]) {
  return status.translations?.[language] || status.name || (status.builtin ? t.statusNames[status.builtin] : '')
}

export function StatusIcon({ icon, color }: { icon: string; color: string }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" strokeWidth="2.5"
      strokeLinecap="round" strokeLinejoin="round" style={{ stroke: color }}>
      <path d={icons[icon] ?? icons.question} />
    </svg>
  )
}

// The name is always written out, so statuses never differ by colour alone.
export function StatusBadge({ status, language }: { status?: StatusLook; language: Language }) {
  if (!status) return null
  return (
    <span className="inline-flex min-w-0 items-center gap-1.5 text-sm font-medium">
      <StatusIcon icon={status.icon} color={status.color} />
      <span className="break-words">{statusName(status, language)}</span>
    </span>
  )
}
