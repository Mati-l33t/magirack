import { useEffect, useRef } from 'react'

/**
 * Shows as many details as fit, by trying the steps in order. What each step leaves out is in board.css.
 * They are measured again when the size or the number of items changes. The steps must be a constant.
 */
export function useRoom<T extends HTMLElement>(items: number, steps: readonly string[]) {
  const box = useRef<T>(null)
  useEffect(() => {
    const element = box.current
    if (!element) return
    const observer = new ResizeObserver(() => {
      for (const step of steps) {
        element.dataset.room = step
        if (element.scrollHeight <= element.clientHeight + 1) break
      }
    })
    observer.observe(element)
    return () => observer.disconnect()
  }, [items, steps])
  return box
}
