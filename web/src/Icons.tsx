// Controls take their icons from Tabler, in the colour of the text.
import { IconChevronRight, IconGripVertical, IconSettings } from '@tabler/icons-react'

export const GearIcon = () => <IconSettings aria-hidden="true" className="size-5 shrink-0" />

export const GripIcon = () => <IconGripVertical aria-hidden="true" className="size-5 shrink-0" />

export const ChevronIcon = ({ open }: { open: boolean }) => <IconChevronRight aria-hidden="true" className={`size-4 shrink-0 transition-transform ${open ? 'rotate-90' : ''}`} />
