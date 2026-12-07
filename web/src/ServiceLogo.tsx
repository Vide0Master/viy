import { imageUrl } from './api'

/** A service's logo, left of its name; the name beside it says what it is. */
export function ServiceLogo({ service }: { service: { id: number; logo?: string; logoDark?: string } }) {
  const { id, logo, logoDark } = service
  const size = 'size-6 shrink-0 object-contain'
  // With only a dark one, the light theme has none.
  return (
    <>
      {logo && <img src={imageUrl(`service-${id}`, logo)} alt="" className={`${size} ${logoDark ? 'only-light' : ''}`} />}
      {logoDark && <img src={imageUrl(`serviceDark-${id}`, logoDark)} alt="" className={`${size} only-dark`} />}
    </>
  )
}
