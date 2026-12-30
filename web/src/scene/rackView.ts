import { useSyncExternalStore } from 'react'
import { create } from 'zustand'
import { useRackRow } from './rackLayout'
import { useSelection } from './useSelection'

/** The rack that an upright window shows, counted from 0. */
export const useNearRack = create<{ rack: number }>(() => ({ rack: 0 }))

const upright = matchMedia('(orientation: portrait)')
const watch = (update: () => void) => {
  upright.addEventListener('change', update)
  return () => upright.removeEventListener('change', update)
}

/**
 * The rack in view, or null when all of them are. Two racks are too wide for an upright window, and next to a page.
 */
export function useRackInView(): number | null {
  const { racks, places } = useRackRow()
  const { selected, beside } = useSelection()
  const near = useNearRack((state) => state.rack)
  const isUpright = useSyncExternalStore(watch, () => upright.matches)
  if (racks.length === 1) return 0
  if (selected) return places[selected]?.rack ?? 0
  return isUpright || beside ? Math.min(near, racks.length - 1) : null
}
