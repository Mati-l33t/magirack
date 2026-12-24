import type { CSSProperties } from 'react'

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
