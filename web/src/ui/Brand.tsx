import type { CSSProperties } from 'react'
import { source } from '../data/source'
import { useSession } from '../state/session'

const picture = (theme: 'dark' | 'light') => `${import.meta.env.BASE_URL}magirack-${theme}.webp`
const shape = { '--shape': `url(${picture('dark')})` } as CSSProperties

/** The logo with the name. Both pictures are there from the start, so the theme can change at once. */
export function Brand() {
  return (
    <span className="brand-name" style={shape}>
      <span className="visually-hidden">MagiRack</span>
      <img className="on-dark" src={picture('dark')} alt="" />
      <img className="on-light" src={picture('light')} alt="" />
    </span>
  )
}

/** The three bars of the logo without the name. */
export const BrandMark = () => (
  <svg viewBox="0 0 22 18" aria-hidden="true">
    <path className="brand-bars" d="M1.2 0h15.6a1.2 1.2 0 0 1 1.2 1.2v2.1a1.2 1.2 0 0 1-1.2 1.2H1.2A1.2 1.2 0 0 1 0 3.3V1.2A1.2 1.2 0 0 1 1.2 0Zm0 13.5h15.6a1.2 1.2 0 0 1 1.2 1.2v2.1a1.2 1.2 0 0 1-1.2 1.2H1.2A1.2 1.2 0 0 1 0 16.8v-2.1a1.2 1.2 0 0 1 1.2-1.2Z" />
    <path fill="currentColor" d="M4.7 6.75h15.6a1.2 1.2 0 0 1 1.2 1.2v2.1a1.2 1.2 0 0 1-1.2 1.2H4.7a1.2 1.2 0 0 1-1.2-1.2v-2.1a1.2 1.2 0 0 1 1.2-1.2Z" />
  </svg>
)

/** The name and logo that the owner chose, or those of MagiRack. */
export function OwnBrand() {
  const { name, logo } = useSession((state) => state.brand)
  if (!name && !logo) return <Brand />
  return (
    <span className="own-brand">
      {logo ? <img src={source.iconUrl(logo)} alt="" /> : <BrandMark />}
      <span className={name ? undefined : 'visually-hidden'}>{name || 'MagiRack'}</span>
    </span>
  )
}
