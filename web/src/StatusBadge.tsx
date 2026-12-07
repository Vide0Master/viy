import { IconAlertTriangle, IconCheck, IconClock, IconFlame, IconInfoCircle, IconLock, IconPlayerPause, IconQuestionMark, IconTool, IconX, type Icon } from '@tabler/icons-react'
import type { StatusLook } from './api'
import { languages, type Language, type Strings } from './i18n'

// The names are the set the server accepts.
export const icons: Record<string, Icon> = {
  check: IconCheck,
  cross: IconX,
  warning: IconAlertTriangle,
  question: IconQuestionMark,
  clock: IconClock,
  lock: IconLock,
  fire: IconFlame,
  wrench: IconTool,
  pause: IconPlayerPause,
  info: IconInfoCircle,
}

/** Announced work stands in the place of a status; in events its ID is -1. */
export const maintenanceLook: StatusLook = { id: -1, builtin: 'maintenance', name: '', icon: 'wrench', color: '#2a78d6' }

export function statusName(status: StatusLook, language: Language, t: Strings = languages[language]) {
  return status.translations?.[language] || status.name || (status.builtin ? t.statusNames[status.builtin] : '')
}

export function StatusIcon({ icon, color }: { icon: string; color: string }) {
  const Shape = icons[icon] ?? icons.question
  return <Shape aria-hidden="true" className="size-5 shrink-0" stroke={2.5} style={{ color }} />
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
