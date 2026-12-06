// Outlines for controls, drawn like the status icons but in the colour of the text.
function Outline({ d, className = 'size-5', width = 2 }: { d: string; className?: string; width?: number }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24" className={`shrink-0 ${className}`} fill="none" stroke="currentColor" strokeWidth={width}
      strokeLinecap="round" strokeLinejoin="round">
      <path d={d} />
    </svg>
  )
}

export const GearIcon = () => (
  <Outline d="M10.3 3h3.4l.5 2.4 1.8 1 2.3-.8 1.7 3-1.8 1.6v2.1l1.8 1.6-1.7 3-2.3-.8-1.8 1-.5 2.4h-3.4l-.5-2.4-1.8-1-2.3.8-1.7-3 1.8-1.6v-2.1L4 8.6l1.7-3 2.3.8 1.8-1zM12 9.2a2.8 2.8 0 1 0 0 5.600 2.8 2.8 0 0 0 0-5.600z" />
)

export const GripIcon = () => <Outline width={3} d="M9 6h.01M15 6h.01M9 12h.01M15 12h.01M9 18h.01M15 18h.01" />

export const ChevronIcon = ({ open }: { open: boolean }) => <Outline d="M9 6l6 6-6 6" className={`size-4 transition-transform ${open ? 'rotate-90' : ''}`} />
