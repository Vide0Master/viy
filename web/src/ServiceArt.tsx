import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { imageUrl, type Affecting } from './api'
import type { Language } from './i18n'
import { captionColor, named } from './rules'
import { fly } from './transitions'

export type Pictured = { id: number; logo?: string; logoDark?: string }

// With only a dark one, the light theme has none.
export function Logo({ service: { id, logo, logoDark }, className, onLoad }:
  { service: Pictured; className: string; onLoad?: (picture: HTMLImageElement, themes: string[]) => void }) {
  return (
    <>
      {logo && <img src={imageUrl(`service-${id}`, logo)} alt="" className={`${className} ${logoDark ? 'only-light' : ''}`}
        onLoad={(e) => onLoad?.(e.currentTarget, logoDark ? ['light'] : ['light', 'dark'])} />}
      {logoDark && <img src={imageUrl(`serviceDark-${id}`, logoDark)} alt="" className={`${className} only-dark`} onLoad={(e) => onLoad?.(e.currentTarget, ['dark'])} />}
    </>
  )
}

// The average colour of the opaque part, and the share that is opaque.
function average(picture: HTMLImageElement): number[] | undefined {
  const side = 16
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = side
  const draw = canvas.getContext('2d', { willReadFrequently: true })
  if (!draw) return
  draw.drawImage(picture, 0, 0, side, side)
  const data = draw.getImageData(0, 0, side, side).data
  const sum = [0, 0, 0, 0]
  for (let i = 0; i < data.length; i += 4) {
    for (let c = 0; c < 3; c++) sum[c] += data[i + c] * data[i + 3]
    sum[3] += data[i + 3]
  }
  if (!sum[3]) return
  return [sum[0] / sum[3], sum[1] / sum[3], sum[2] / sum[3], sum[3] / (255 * side * side)]
}

// Both themes are worked out at once, so changing the theme needs nothing; index.css picks.
function tellCaptions(picture: HTMLImageElement, themes: string[]) {
  const row = picture.closest<HTMLElement>('.arted')
  const colour = average(picture)
  if (!row || !colour) return
  for (const theme of themes) {
    // The strengths of .art-haze, at rest and under the pointer.
    for (const [suffix, strength] of [['', 0.4], ['-hover', 0.6]] as const) {
      const name = `--lit-${theme}${suffix}`
      const value = captionColor(colour, theme === 'dark', strength)
      if (value) row.style.setProperty(name, value)
      else row.style.removeProperty(name)
    }
  }
}

/** The light a service's logo casts on its row. The row needs the class "arted" to stay above it. */
export function ServiceGlow({ service }: { service: Pictured }) {
  if (!service.logo && !service.logoDark) return null
  return (
    <div aria-hidden="true" className="art">
      <Logo service={service} className="art-haze" onLoad={tellCaptions} />
    </div>
  )
}

/** A service's name with its logo before it. */
export function ServiceName({ service, children }: { service: Pictured; children: ReactNode }) {
  return (
    <span className="inline-flex max-w-full items-center gap-2 align-middle">
      <Logo service={service} className="size-6 shrink-0 rounded-md object-contain" />
      <span className="min-w-0 break-words">{children}</span>
    </span>
  )
}

/** The services a notice is about, each as a small card, no wider than it has to be. */
export function ServiceChips({ services, language }: { services: Affecting[]; language: Language }) {
  if (services.length === 0) return null
  return (
    <div className="flex flex-wrap gap-2">
      {services.map((s) => {
        const look = `chip arted relative flex min-h-9 max-w-full min-w-0 items-center rounded-lg bg-card py-1.5 pr-2.5 text-sm font-medium shadow-sm ${s.logo || s.logoDark ? 'pl-1.5' : 'pl-2.5'}`
        const inside = (
          <>
            <ServiceGlow service={s} />
            <ServiceName service={s}>{named(s, language)}</ServiceName>
          </>
        )
        // The panel says where its chips lead; on the public page only a service with a page of its own has one.
        const to = s.to ?? (s.page ? `/services/${s.id}` : undefined)
        return to
          ? <Link key={s.id} to={to} className={`${look} transition hover:ring-1 hover:ring-accent-ink`} onClick={s.to ? undefined : (e) => fly(e, to)}>{inside}</Link>
          : <span key={s.id} className={look}>{inside}</span>
      })}
    </div>
  )
}
