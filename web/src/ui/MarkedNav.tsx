import { useLayoutEffect, useRef } from 'react'
import type { ReactNode } from 'react'

interface MarkedNavProps {
  label: string
  className: string
  children: ReactNode
}

/** Buttons with a light that slides to the current one, which has the attribute "aria-current". */
export function MarkedNav({ label, className, children }: MarkedNavProps) {
  const nav = useRef<HTMLElement>(null)

  useLayoutEffect(() => {
    const element = nav.current
    if (!element) return
    const place = () => {
      const current = element.querySelector<HTMLElement>('[aria-current="page"], [aria-current="true"]')
      element.dataset.marked = String(current !== null)
      if (!current) return
      element.style.setProperty('--marker-left', `${current.offsetLeft}px`)
      element.style.setProperty('--marker-width', `${current.offsetWidth}px`)
    }
    // The widths change when the font arrives and when a number is added to a name.
    const sizes = new ResizeObserver(place)
    const marks = new MutationObserver(place)
    for (const button of element.children) sizes.observe(button)
    marks.observe(element, { subtree: true, childList: true, attributeFilter: ['aria-current'] })
    place()
    return () => {
      sizes.disconnect()
      marks.disconnect()
    }
  }, [])

  return (
    <nav ref={nav} className={`marked ${className}`} aria-label={label}>
      {children}
    </nav>
  )
}
