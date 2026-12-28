import { useMemo } from 'react'
import type { DeviceId, NasId, NeighbourId } from '../data/types'
import { useApp } from '../state/app'
import { isComputer, useComputers } from '../state/computers'
import type { ComputerId } from '../state/computers'
import { useNasServers } from '../state/nas'
import { isNas } from '../state/route'
import layout from './layout.json'

const UNIT = layout.rackUnit
/** Smallest rack. It has room for three servers. */
const USUAL_UNITS = 12
/** The firewall, the switch and the console, with a gap below them. */
const TOP_UNITS = 4
const SERVER_UNITS = 2
const NAS_UNITS = 2
const UPS_UNITS = 2
/** The lowest NAS stands a little above the floor when there is room. */
const NAS_SLOT = 2
/** The UPS is heavy, so it is below everything else. */
const UPS_SLOT = 1
const GAP = 1

export interface Present extends Record<NeighbourId, boolean> {
  servers: ComputerId[]
  nasServers: NasId[]
}

export interface RackPlan {
  units: number
  height: number
  /** How much taller it is than the smallest rack. */
  extra: number
  /** From the top to the bottom. */
  devices: DeviceId[]
  /** Lower edge of each device. */
  heights: Record<DeviceId | 'console', number>
  /** Units that are not in use. */
  blanks: number[]
}

/** Gives every device its place. The first server is at the top, and the rack grows when there are many. */
export function planRack({ servers, nasServers, ...has }: Present): RackPlan {
  const [serverUnits, nasUnits, upsUnits] = [servers.length * SERVER_UNITS, nasServers.length * NAS_UNITS, has.ups ? UPS_UNITS : 0]
  const units = Math.max(USUAL_UNITS, TOP_UNITS + serverUnits + nasUnits + upsUnits)
  const top = units - TOP_UNITS
  const room = top - serverUnits - nasUnits - upsUnits - GAP
  const ups = Math.max(0, Math.min(UPS_SLOT, room))
  const nas = has.ups ? ups + UPS_UNITS : Math.max(0, Math.min(NAS_SLOT, room))
  const [firewall, network, console] = [top + 1, top + 2, top + 3]

  const used = new Set([console])
  const heights = { console: console * UNIT } as RackPlan['heights']
  const place = (id: DeviceId, unit: number, size: number) => {
    heights[id] = unit * UNIT
    for (let index = 0; index < size; index++) used.add(unit + index)
  }
  if (has.switch) place('switch', network, 1)
  if (has.firewall) place('firewall', firewall, 1)
  servers.forEach((id, index) => place(id, top - (index + 1) * SERVER_UNITS, SERVER_UNITS))
  nasServers.forEach((id, index) => place(id, nas + (nasServers.length - index - 1) * NAS_UNITS, NAS_UNITS))
  if (has.ups) place('ups', ups, UPS_UNITS)

  return {
    units,
    height: units * UNIT,
    extra: (units - USUAL_UNITS) * UNIT,
    devices: [...(has.switch ? ['switch' as const] : []), ...(has.firewall ? ['firewall' as const] : []), ...servers, ...nasServers, ...(has.ups ? ['ups' as const] : [])],
    heights,
    blanks: Array.from({ length: units }, (_, unit) => unit).filter((unit) => !used.has(unit)),
  }
}

export function useRackPlan() {
  const servers = useComputers()
  const nasServers = useNasServers()
  const others = useApp((state) => state.integrations)
  return useMemo(() => planRack({ ...others, servers, nasServers }), [servers, nasServers, others])
}

/** Measures of a device. */
export const sizeOf = (id: DeviceId) => layout[isComputer(id) ? 'server' : isNas(id) ? 'nas' : id]
