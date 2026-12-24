import { useLayoutEffect } from 'react'
import type { RefObject } from 'react'
import { create } from 'zustand'

/** Parts of the window that the bars cover, in pixels. The rack is shown in the space between them. */
interface Frame {
  top: number
  left: number
  bottom: number
  /** Height of the timeline, which lies above the bar at the bottom. */
  timeline: number
}

const NOTHING: Frame = { top: 0, left: 0, bottom: 0, timeline: 0 }

export const useFrameSize = create<Frame>(() => NOTHING)

/** Keeps the size of a bar. A bar that is higher than wide stands at the left side. */
export function useFrameEdge(bar: RefObject<HTMLElement | null>, edge: 'top' | 'bottom') {
  useLayoutEffect(() => {
    const element = bar.current
    if (!element) return
    const clear = edge === 'top' ? { top: 0 } : { left: 0, bottom: 0 }
    const measure = () => {
      const { width, height } = element.getBoundingClientRect()
      if (edge === 'top') useFrameSize.setState({ top: height })
      else useFrameSize.setState(height > width ? { left: width, bottom: 0 } : { left: 0, bottom: height })
    }
    const observer = new ResizeObserver(measure)
    observer.observe(element)
    measure()
    return () => {
      observer.disconnect()
      useFrameSize.setState(clear)
    }
  }, [bar, edge])
}
