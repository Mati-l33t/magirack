import { useMemo } from 'react'
import type { DeviceId, NeighbourId } from '../data/types'
import { useApp } from '../state/app'
import { useServers } from '../state/hosts'
import { isServer } from '../state/route'
import layout from './layout.json'

const UNIT = layout.rackUnit
/** Smallest rack. It has room for three servers. */
const USUAL_UNITS = 12
/** The firewall, the switch and the console, with a gap below them. */
const TOP_UNITS = 4
const SERVER_UNITS = 2
const NAS_UNITS = 2
const UPS_UNITS = 2
/** The NAS stands a little above the floor when there is room. */
const NAS_SLOT = 2
/** The UPS is heavy, so it is below everything else. */
const UPS_SLOT = 1
const GAP = 1

export type Present = Record<NeighbourId, boolean>

export interface RackPlan {
  units: number
  height: number
  /** How much taller it is than the smallest rack. */
  extra: number
  /** Lower edge of each device. */
  heights: Record<DeviceId | 'console', number>
  /** Units that are not in use. */
  blanks: number[]
}

/** Gives every device its place. The first server is at the top, and the rack grows when there are many. */
export function planRack(servers: DeviceId[], has: Present): RackPlan {
  const needed = TOP_UNITS + servers.length * SERVER_UNITS + (has.nas ? NAS_UNITS : 0) + (has.ups ? UPS_UNITS : 0)
  const units = Math.max(USUAL_UNITS, needed)
  const top = units - TOP_UNITS
  const lowest = top - servers.length * SERVER_UNITS
  const room = lowest - (has.nas ? NAS_UNITS : 0) - (has.ups ? UPS_UNITS : 0) - GAP
  const ups = Math.max(0, Math.min(UPS_SLOT, room))
  const nas = has.ups ? ups + UPS_UNITS : Math.max(0, Math.min(NAS_SLOT, room))
  const [firewall, network, console] = [top + 1, top + 2, top + 3]

  const used = new Set([console, ...Array.from({ length: servers.length * SERVER_UNITS }, (_, index) => lowest + index)])
  if (has.nas) for (let unit = 0; unit < NAS_UNITS; unit++) used.add(nas + unit)
  if (has.ups) for (let unit = 0; unit < UPS_UNITS; unit++) used.add(ups + unit)
  if (has.firewall) used.add(firewall)
  if (has.switch) used.add(network)

  const heights = { ups: ups * UNIT, nas: nas * UNIT, firewall: firewall * UNIT, switch: network * UNIT, console: console * UNIT } as RackPlan['heights']
  servers.forEach((id, index) => {
    heights[id] = (top - (index + 1) * SERVER_UNITS) * UNIT
  })
  return {
    units,
    height: units * UNIT,
    extra: (units - USUAL_UNITS) * UNIT,
    heights,
    blanks: Array.from({ length: units }, (_, unit) => unit).filter((unit) => !used.has(unit)),
  }
}

export function useRackPlan() {
  const servers = useServers()
  const present = useApp((state) => state.integrations)
  return useMemo(() => planRack(servers, present), [servers, present])
}

/** Measures of a device. */
export const sizeOf = (id: DeviceId) => layout[isServer(id) ? 'server' : id]
