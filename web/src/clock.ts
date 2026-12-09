import { timeTag } from './rules'

const system = new Intl.DateTimeFormat()
const hourCycle = system.resolvedOptions().hourCycle
const monthFirst = system.formatToParts(new Date(2027, 0, 20)).find((p) => p.type === 'month' || p.type === 'day')?.type === 'month'

/** What to hand to toLocale…String: the language of the site, the clock and date order of the system. */
export const tag = (language: string) => timeTag(language, hourCycle, monthFirst)
