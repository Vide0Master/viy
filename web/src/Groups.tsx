import { useState, type ReactNode } from 'react'
import type { Strings } from './i18n'
import { Button, IconButton } from './Controls'

export type Act = (action: () => Promise<unknown>) => Promise<void>

/** A button that asks first; it deletes unless `yes` words something else. */
export function ConfirmButton({ t, label, question, onYes, icon, yes }: { t: Strings; label: string; question: string; onYes: () => void; icon?: ReactNode; yes?: string }) {
  const [asking, setAsking] = useState(false)
  if (!asking && icon) return <IconButton danger icon={icon} label={label} onClick={() => setAsking(true)} />
  if (!asking) return <Button type="button" variant={label === t.remove ? 'remove' : 'quiet'} onClick={() => setAsking(true)}>{label}</Button>
  return (
    <span className="flex basis-full flex-wrap items-center gap-2">
      <span className="text-sm">{question}</span>
      <Button type="button" variant={yes ? 'primary' : 'danger'} onClick={() => { setAsking(false); onYes() }}>{yes ?? t.removeYes}</Button>
      <Button type="button" onClick={() => setAsking(false)}>{t.cancel}</Button>
    </span>
  )
}
