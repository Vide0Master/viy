// What every list that is ordered by dragging shares: mouse, touch and keyboard.
import { closestCenter, DndContext, KeyboardSensor, PointerSensor, useSensor, useSensors, type Announcements } from '@dnd-kit/core'
import { SortableContext, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import { useState, type ReactNode } from 'react'
import { GripIcon } from './Icons'
import type { Strings } from './i18n'
import { reordered } from './rules'

export function useDragSensors() {
  return useSensors(
    // A few pixels of movement, so that a click on the handle stays a click.
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )
}

export function dragAccessibility(t: Strings) {
  const announcements: Announcements = {
    onDragStart: () => t.dnd.picked,
    onDragOver: () => t.dnd.moved,
    onDragEnd: () => t.dnd.dropped,
    onDragCancel: () => t.dnd.cancelled,
  }
  return { announcements, screenReaderInstructions: { draggable: t.dnd.help } }
}

/** One draggable element: where to hang it, how it looks meanwhile, and its handle. */
export function useDragItem(t: Strings, id: string | number, name: string) {
  const { setNodeRef, setActivatorNodeRef, attributes, listeners, transform, transition, isDragging } = useSortable({ id })
  return {
    setNodeRef,
    style: { transform: CSS.Translate.toString(transform), transition },
    lifted: isDragging ? 'relative z-10 rounded-xl bg-card shadow-lg' : '',
    handle: (
      <button type="button" ref={setActivatorNodeRef} {...attributes} {...listeners} aria-label={`${t.drag}: ${name}`}
        className="-ml-1 cursor-grab touch-none rounded-lg p-1 text-slate-400 hover:text-slate-700 active:cursor-grabbing">
        <GripIcon />
      </button>
    ),
  }
}

/** A single list; the new order shows at once and is kept until it is saved. */
export function SortableList({ t, ids, onOrder, className, children }:
  { t: Strings; ids: number[]; onOrder: (ids: number[]) => Promise<void>; className: string; children: (ids: number[]) => ReactNode }) {
  const sensors = useDragSensors()
  const [draft, setDraft] = useState<number[]>()
  const shown = draft ?? ids
  return (
    <DndContext sensors={sensors} collisionDetection={closestCenter} accessibility={dragAccessibility(t)}
      onDragEnd={({ active, over }) => {
        if (!over) return
        const next = reordered(shown, Number(active.id), Number(over.id))
        if (next === shown) return
        setDraft(next)
        void onOrder(next).finally(() => setDraft(undefined))
      }}>
      <SortableContext items={shown} strategy={verticalListSortingStrategy}>
        <ul className={className}>{children(shown)}</ul>
      </SortableContext>
    </DndContext>
  )
}
