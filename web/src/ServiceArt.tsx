import { imageUrl } from './api'

export type Pictured = { id: number; logo?: string; logoDark?: string; art?: 'logo' | 'banner'; side?: 'left' | 'center' | 'right' }

/**
 * A service's picture, behind its row: sharp on one side and blurred around it, so the row takes its
 * colours. The row needs the class "arted" to stay above it; the name there says what the service is.
 */
export function ServiceArt({ service }: { service: Pictured }) {
  const { id, logo, logoDark, art = 'logo', side = 'left' } = service
  if (!logo && !logoDark) return null
  // With only a dark one, the light theme has none.
  const layer = (name: string) => (
    <>
      {logo && <img src={imageUrl(`service-${id}`, logo)} alt="" className={`${name} ${logoDark ? 'only-light' : ''}`} />}
      {logoDark && <img src={imageUrl(`serviceDark-${id}`, logoDark)} alt="" className={`${name} only-dark`} />}
    </>
  )
  return (
    <div aria-hidden="true" className={`art art-${art} art-${side}`}>
      {layer('art-haze')}
      {layer('art-sharp')}
    </div>
  )
}
