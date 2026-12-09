import { IconPencil, IconTrash } from '@tabler/icons-react'
import { useState } from 'react'
import { request, type Service, type Tag } from './api'
import { ConfirmButton } from './Groups'
import { languages, type Language } from './i18n'
import { named } from './rules'
import { ServiceName } from './ServiceArt'
import { choice, Window } from './Window'

export function TagsSection({ language, tags, services, act, reload }:
  { language: Language; tags: Tag[]; services: Service[]; act: (action: () => Promise<unknown>) => unknown; reload: () => Promise<unknown> }) {
  const t = languages[language]
  const [open, setOpen] = useState<{ of?: Tag }>()
  const send = async (f: FormData) => {
    const body = { name: f.get('name'), services: f.getAll('services').map(Number) }
    await request(open?.of ? 'PUT' : 'POST', open?.of ? `/api/tags/${open.of.id}` : '/api/tags', body)
    await reload()
  }
  return (
    <section className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-lg font-semibold">{t.tabs.tags}</h2>
        <button type="button" className="button" onClick={() => setOpen({})}>{t.tags.add}</button>
      </div>
      <p className="text-sm text-slate-500">{t.tags.hint}</p>
      {tags.map((tag) => (
        <div key={tag.id} className="card flex flex-wrap items-center gap-x-2 gap-y-1 px-4 py-2 text-sm">
          <h3 className="min-w-0 flex-1 text-base font-semibold break-words">{tag.name}</h3>
          <span className="text-slate-500">{t.tags.count}: {tag.services.length}</span>
          <button type="button" className="shrink-0 cursor-pointer rounded-full p-1.5 text-slate-500 transition hover:bg-slate-500/15 hover:text-accent-ink"
            aria-label={t.incidents.edit} title={t.incidents.edit} onClick={() => setOpen({ of: tag })}>
            <IconPencil aria-hidden="true" className="size-4.5" />
          </button>
          <ConfirmButton t={t} label={t.remove} question={t.tags.remove} onYes={() => void act(() => request('DELETE', `/api/tags/${tag.id}`))}
            icon={<IconTrash aria-hidden="true" className="size-4.5" />} />
        </div>
      ))}
      {open && (
        <Window t={t} title={open.of ? t.incidents.edit : t.tags.add} send={send} onClose={() => setOpen(undefined)}>
          <label className="flex flex-col gap-1">{t.incidents.name}<input name="name" className="input" maxLength={40} defaultValue={open.of?.name} /></label>
          <fieldset>
            <legend className="mb-1">{t.incidents.services}</legend>
            <div className="flex flex-wrap gap-2">
              {services.map((s) => (
                <label key={s.id} className={choice}>
                  <input type="checkbox" name="services" value={s.id} className="sr-only" defaultChecked={open.of?.services.includes(s.id)} />
                  <ServiceName service={s}>{named(s, language)}</ServiceName>
                </label>
              ))}
            </div>
          </fieldset>
        </Window>
      )}
    </section>
  )
}
