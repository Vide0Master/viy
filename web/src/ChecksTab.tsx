import { IconEyeOff } from '@tabler/icons-react'
import { useState } from 'react'
import type { Config, LiveState, Service } from './api'
import { languages, type Language } from './i18n'
import { CheckChips, checkTypes, Tab } from './Layout'
import { named, sortChecks } from './rules'
import { ServiceName } from './ServiceArt'
import { StatusBadge } from './StatusBadge'
import { Select } from './Controls'

/** Every check of every service, as cards; a card opens its service. */
export function ChecksTab({ language, config, live, onEdit }: { language: Language; config: Config; live: LiveState; onEdit: (service: Service) => void }) {
  const t = languages[language]
  // What is left out: a service by its id, a type by its name; '' leaves nothing out.
  const [only, setOnly] = useState({ service: '', type: '' })
  const rows = sortChecks(config.services.flatMap((service) => service.checks.map((check) => ({ service, check, name: named(service, language), type: check.type }))), 'service')
    .filter((r) => (!only.service || String(r.service.id) === only.service) && (!only.type || r.type === only.type))
  return (
    <Tab title={t.tabs.checks} hint={t.checksTab.hint}
      action={(
        <div className="flex flex-wrap items-center gap-2">
          <Select aria-label={t.checksTab.service} value={only.service} onChange={(e) => setOnly({ ...only, service: e.target.value })}>
            <option value="">{t.checksTab.allServices}</option>
            {config.services.filter((s) => s.checks.length > 0).map((s) => <option key={s.id} value={s.id}>{named(s, language)}</option>)}
          </Select>
          <Select aria-label={t.checksTab.type} value={only.type} onChange={(e) => setOnly({ ...only, type: e.target.value })}>
            <option value="">{t.checksTab.allTypes}</option>
            {checkTypes.map((x) => <option key={x} value={x}>{x.toUpperCase()}</option>)}
          </Select>
        </div>
      )}>
      {rows.length === 0 && <p className="text-slate-500">{t.checksTab.none}</p>}
      <ul className="flex flex-col gap-2">
        {rows.map(({ service, check: c }) => {
          // A card says only whether its check works; warnings such as slowness are not failures.
          const state = live.services.find((s) => s.id === service.id)?.checks.find((s) => s.id === c.id)
          const fail = state?.last ? !state.last.ok || config.statuses.find((s) => s.id === state.status)?.effect === 'outage' : undefined
          const look = config.statuses.find((s) => s.builtin === (fail ? 'down' : 'up'))
          return (
            <li key={`${service.id}-${c.id}`}>
              <button type="button" onClick={() => onEdit(service)} className="card flex w-full cursor-pointer flex-wrap items-center gap-x-3 gap-y-3 overflow-hidden p-4 text-left transition hover:bg-slate-500/5">
                <span className="min-w-0 flex-1"><CheckChips corner="-mt-4 -ml-4" type={c.type} target={c.target} agent={c.agent} /></span>
                {c.internal && <span title={t.checksTab.hidden} className="inline-flex items-center gap-1 text-xs text-slate-500"><IconEyeOff aria-hidden="true" className="size-4" />{t.visibility.internal}</span>}
                {fail === undefined ? <span className="text-sm text-slate-500">{t.noResult}</span> : <StatusBadge status={look && { ...look, name: fail ? 'Fail' : 'OK', translations: undefined }} language={language} />}
                <span className="basis-full text-sm text-slate-500"><ServiceName service={service}>{named(service, language)}</ServiceName></span>
              </button>
            </li>
          )
        })}
      </ul>
    </Tab>
  )
}
