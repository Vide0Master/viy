import {
  closestCenter, closestCorners, DndContext, pointerWithin, useDroppable, type CollisionDetection, type DragEndEvent, type DragOverEvent,
} from '@dnd-kit/core'
import { SortableContext, verticalListSortingStrategy } from '@dnd-kit/sortable'
import { useState, type ReactNode } from 'react'
import { Tab } from './Layout'
import { IconTrash } from '@tabler/icons-react'
import { Link } from 'react-router'
import { request, type Config, type Group, type LiveState, type Service, type Status } from './api'
import { dragAccessibility, useDragItem, useDragSensors } from './Drag'
import { ConfirmButton, type Act } from './Groups'
import { ChevronIcon } from './Icons'
import { languages, type Language } from './i18n'
import { ServiceGlow, ServiceName } from './ServiceArt'
import { flat, moveService, named, placeOf, reordered, type Shelf } from './rules'
import { StatusBadge, statusName } from './StatusBadge'
import { Button, Select } from './Controls'
import { EditableText } from './EditableText'

type Props = { top?: ReactNode; language: Language; config: Config; live: LiveState; act: Act; reload: () => Promise<void>; onAdd: () => void }

const rows = 'divide-y divide-slate-200'
const row = 'arted relative flex flex-wrap items-center gap-x-3 gap-y-2 px-3 py-3'
const block = 'card'
const folded = 'viy.collapsed'

// "g:" names a group, "s:" a service.
const target = (id: string): { service: number } | { group: number } =>
  (id.startsWith('s:') ? { service: Number(id.slice(2)) } : { group: Number(id.slice(2)) })

const collide: CollisionDetection = (args) => {
  // A group moves among groups only; the block of the ungrouped stays first.
  if (String(args.active.id).startsWith('g:')) {
    return closestCenter({ ...args, droppableContainers: args.droppableContainers.filter((c) => String(c.id).startsWith('g:') && c.id !== 'g:0') })
  }
  const under = pointerWithin(args)
  if (under.length === 0) return closestCorners(args) // the keyboard has no pointer
  const services = under.filter((hit) => String(hit.id).startsWith('s:'))
  return services.length > 0 ? services : under
}

const below = ({ active, over }: DragOverEvent) => {
  const dragged = active.rect.current.translated
  return !!dragged && !!over && dragged.top > over.rect.top + over.rect.height / 2
}

/** Groups as blocks with their services, all ordered by dragging. */
export function ServicesTab({ top, language, config, live, act, onAdd }: Props) {
  const t = languages[language]
  const sensors = useDragSensors()
  const [draft, setDraft] = useState<Shelf[]>()
  const [groupDraft, setGroupDraft] = useState<number[]>()
  // Folding in the admin is a matter of this browser only.
  const [collapsed, setCollapsed] = useState<number[]>(() => JSON.parse(localStorage.getItem(folded) ?? '[]'))

  const stored: Shelf[] = [0, ...config.groups.map((g) => g.id)]
    .map((group) => ({ group, ids: config.services.filter((s) => s.group === group).map((s) => s.id) }))
  const layout = draft ?? stored
  const groupIds = groupDraft ?? config.groups.map((g) => g.id)

  function toggle(id: number) {
    const next = collapsed.includes(id) ? collapsed.filter((x) => x !== id) : [...collapsed, id]
    localStorage.setItem(folded, JSON.stringify(next))
    setCollapsed(next)
  }

  function dragOver(e: DragOverEvent) {
    const id = String(e.active.id)
    if (!draft || !e.over || !id.startsWith('s:')) return
    const service = Number(id.slice(2))
    const over = target(String(e.over.id))
    const to = 'group' in over ? over.group : placeOf(draft, over.service)!
    // Within a group the list parts by itself; a folded group takes the service only when dropped.
    if (to !== placeOf(draft, service) && !collapsed.includes(to)) setDraft(moveService(draft, service, over, below(e)))
  }

  function dragEnd(e: DragEndEvent) {
    const id = String(e.active.id)
    const number = Number(id.slice(2))
    if (id.startsWith('g:')) {
      if (!e.over) return
      const next = reordered(groupIds, number, Number(String(e.over.id).slice(2)))
      if (next === groupIds) return
      setGroupDraft(next)
      void act(() => request('POST', '/api/order/groups', { ids: next })).finally(() => setGroupDraft(undefined))
      return
    }
    const next = e.over ? moveService(layout, number, target(String(e.over.id)), below(e)) : stored
    const group = placeOf(next, number)!
    if (group === placeOf(stored, number) && flat(next).join() === flat(stored).join()) return setDraft(undefined)
    setDraft(next)
    void act(() => request('POST', `/api/services/${number}/move`, { group, ids: flat(next) })).finally(() => setDraft(undefined))
  }

  const noData = config.statuses.find((s) => s.builtin === 'nodata')
  const rowsOf = (ids: number[]) => (
    <SortableContext items={ids.map((id) => `s:${id}`)} strategy={verticalListSortingStrategy}>
      <ul className={rows}>
        {ids.map((id) => {
          const service = config.services.find((s) => s.id === id)
          if (!service) return null
          const state = live.services.find((x) => x.id === id)
          const status = config.statuses.find((x) => x.id === state?.full) ?? noData
          return <ServiceRow key={id} language={language} service={service} status={status} state={state} statuses={config.statuses} act={act} />
        })}
        {ids.length === 0 && <li className="px-3 py-3 text-sm text-slate-500">{t.dropHere}</li>}
      </ul>
    </SortableContext>
  )

  const loose = layout[0].ids

  return (
    <Tab title={t.tabs.services} action={<>
      <Button type="button" onClick={() => void act(() => request('POST', '/api/groups', { name: t.newGroup, display: 'expanded', worseThan: 0 }))}>{t.addGroup}</Button>
      <Button variant="primary" type="button" onClick={onAdd}>{t.addService}</Button>
    </>}>
      {top}
      {config.services.length === 0 && <p className="text-slate-500">{t.noServices}</p>}
      <DndContext sensors={sensors} collisionDetection={collide} accessibility={dragAccessibility(t)}
        // Only a dragged service gets a draft of the shelves; one left behind would hide later changes.
        onDragStart={(e) => { if (String(e.active.id).startsWith('s:')) setDraft(stored) }}
        onDragOver={dragOver} onDragEnd={dragEnd} onDragCancel={() => setDraft(undefined)}>
        {(loose.length > 0 || config.groups.length > 0) && (
          <Loose title={config.groups.length > 0 ? t.ungrouped : ''}>{rowsOf(loose)}</Loose>
        )}
        <SortableContext items={groupIds.map((id) => `g:${id}`)} strategy={verticalListSortingStrategy}>
          {groupIds.map((id) => {
            const group = config.groups.find((g) => g.id === id)
            if (!group) return null
            const ids = layout.find((s) => s.group === id)?.ids ?? []
            return (
              <GroupBlock key={id} language={language} group={group} count={ids.length} shut={collapsed.includes(id)} statuses={config.statuses} act={act}
                onToggle={() => toggle(id)}>
                {!collapsed.includes(id) && rowsOf(ids)}
              </GroupBlock>
            )
          })}
        </SortableContext>
      </DndContext>
    </Tab>
  )
}

function Loose({ title, children }: { title: string; children: React.ReactNode }) {
  const { setNodeRef } = useDroppable({ id: 'g:0' })
  return (
    <section ref={setNodeRef} className={block}>
      {title && <h2 className="rounded-t-2xl border-b border-slate-200 px-4 py-2 text-sm font-semibold text-slate-500">{title}</h2>}
      {children}
    </section>
  )
}

function GroupBlock({ language, group, count, shut, statuses, act, onToggle, children }:
  { language: Language; group: Group; count: number; shut: boolean; statuses: Status[]; act: Act; onToggle: () => void; children: React.ReactNode }) {
  const t = languages[language]
  const { setNodeRef, style, lifted, handle } = useDragItem(t, `g:${group.id}`, group.name)
  const ranked = statuses.filter((s) => s.builtin !== 'nodata' && s.builtin !== 'maintenance')
  // Every change goes to the server at once.
  const put = (change: Partial<Group>) => void act(() => request('PUT', `/api/groups/${group.id}`, { ...group, ...change }))
  function show(display: Group['display']) {
    // "Operational" to start with: any trouble then opens the group.
    const usual = ranked.find((s) => s.builtin === 'up') ?? ranked[0]
    put({ display, worseThan: display === 'worse' ? group.worseThan || usual.id : 0 })
  }
  return (
    <section ref={setNodeRef} style={style} className={`${block} ${lifted}`}>
      <div className={`flex flex-wrap items-center gap-2 border-slate-200 px-3 py-2 ${shut ? '' : 'border-b'}`}>
        {handle}
        <h2 className="flex min-w-0 flex-1 items-center text-lg font-semibold">
          <EditableText t={t} label={t.renameGroup} value={group.name} maxLength={80}
            shown={(
              <button type="button" className="flex min-w-0 cursor-pointer items-center gap-2 text-left" aria-expanded={!shut} onClick={onToggle}>
                <ChevronIcon open={!shut} />
                <span className="min-w-0 break-words">{group.name}</span>
                <span className="text-sm font-normal text-slate-500">{count}</span>
              </button>
            )}
            onSave={({ name }) => put({ name })} />
        </h2>
        <Select aria-label={t.groupDisplay} value={group.display} onChange={(e) => show(e.target.value as Group['display'])}>
          <option value="expanded">{t.displays.expanded}</option>
          <option value="collapsed">{t.displays.collapsed}</option>
          <option value="worse">{t.displays.worse}</option>
        </Select>
        {group.display === 'worse' && (
          <Select aria-label={t.worseThan} value={group.worseThan} onChange={(e) => put({ worseThan: Number(e.target.value) })}>
            {ranked.map((s) => <option key={s.id} value={s.id}>{statusName(s, language)}</option>)}
          </Select>
        )}
        <ConfirmButton t={t} label={t.remove} question={t.removeGroup} icon={<IconTrash aria-hidden="true" className="size-4" />}
          onYes={() => void act(() => request('DELETE', `/api/groups/${group.id}`))} />
      </div>
      {children}
    </section>
  )
}

function ServiceRow({ language, service, status, state, statuses, act }:
  { language: Language; service: Service; status?: Status; state?: LiveState['services'][number]; statuses: Status[]; act: Act }) {
  const t = languages[language]
  const [open, setOpen] = useState(false)
  // With checks already passing there is no "data returned" moment to wait for.
  const passing = statuses.find((s) => s.id === state?.auto)?.effect === 'ok'
  const set = (manual: number, untilData: boolean) => void act(() => request('PUT', `/api/services/${service.id}/manual`, { status: manual, untilData }))
  const { setNodeRef, style, lifted, handle } = useDragItem(t, `s:${service.id}`, named(service, language))
  return (
    <li ref={setNodeRef} style={style} className={`${row} ${lifted}`}>
      <ServiceGlow service={service} />
      {handle}
      <div className="min-w-0 flex-1">
        <Link className="font-medium break-words hover:underline" to={`/admin/services/${service.id}`}><ServiceName service={service}>{named(service, language)}</ServiceName></Link>
        {service.checks.some((c) => !c.agent) && <div className="text-sm text-orange-700">{t.noAgentMark}</div>}
        {state?.source && <div className="text-sm text-slate-500">{t.manual.sources[state.source]}</div>}
        {state && state.full !== state.status && (
          <div className="flex flex-wrap items-center gap-1.5 text-sm text-slate-500">
            {t.history.view}: <StatusBadge status={statuses.find((s) => s.id === state.status) ?? statuses.find((s) => s.builtin === 'nodata')} language={language} />
          </div>
        )}
      </div>
      <Button className="ml-auto" type="button" aria-expanded={open} title={t.manual.title} onClick={() => setOpen(!open)}>
        <StatusBadge status={status} language={language} />
      </Button>
      {open && (
        <div className="appear flex basis-full flex-wrap items-center gap-x-4 gap-y-2 text-sm">
          <label className="flex items-center gap-2">
            {t.manual.title}
            <Select value={service.manual ?? 0} onChange={(e) => set(Number(e.target.value), service.manual ? !!service.manualUntilData : true)}>
              <option value={0}>{t.manual.auto}</option>
              {statuses.filter((s) => s.builtin !== 'nodata').map((s) => <option key={s.id} value={s.id}>{statusName(s, language)}</option>)}
            </Select>
          </label>
          {!!service.manual && !passing && (
            <label className="flex items-center gap-1.5">
              <input type="checkbox" checked={!!service.manualUntilData} onChange={(e) => set(service.manual!, e.target.checked)} />
              {t.manual.untilData}
            </label>
          )}
        </div>
      )}
    </li>
  )
}
