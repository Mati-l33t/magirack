import { useMemo } from 'react'
import type { DeviceId, NasId, NeighbourId, RackNumbers } from '../data/types'
import { useApp } from '../state/app'
import { isComputer, useComputers } from '../state/computers'
import type { ComputerId } from '../state/computers'
import { useNasServers } from '../state/nas'
import { isNas } from '../state/route'
import layout from './layout.json'

const UNIT = layout.rackUnit
/** Smallest rack. It has room for three servers. */
const USUAL_UNITS = 12
/** The devices of one unit, from the top. A gap is below them. */
const SMALL = ['console', 'switch', 'firewall'] as const
const SERVER_UNITS = 2
const NAS_UNITS = 2
const UPS_UNITS = 2
/** The lowest NAS stands a little above the floor when there is room. */
const NAS_SLOT = 2
/** The UPS is heavy, so it is below everything else. */
const UPS_SLOT = 1
const GAP = 1
/** From the middle of one rack to the middle of the next. The cables and the power strip have their place in between. */
export const RACK_PITCH = 7
export const SECOND = 2

export interface Present extends Record<NeighbourId, boolean> {
  servers: ComputerId[]
  nasServers: NasId[]
}

export interface RackPlan {
  /** Middle of the rack. */
  x: number
  units: number
  height: number
  /** From the top to the bottom. */
  devices: DeviceId[]
  /** Lower edge of each device in this rack. Only the first rack has the console. */
  heights: Partial<Record<DeviceId | 'console', number>>
  /** Units that are not in use. */
  blanks: number[]
}

export interface Place {
  /** Which of the racks, counted from 0. */
  rack: number
  x: number
  y: number
}

export interface RackRow {
  /** From the left to the right. All of them have the same height. */
  racks: RackPlan[]
  height: number
  /** How much taller they are than the smallest rack. */
  extra: number
  devices: DeviceId[]
  places: Partial<Record<DeviceId, Place>>
  /** Lower edge of the console. */
  console: Place
}

/** Units at the top for the small devices. The first rack keeps one for each of them, so that nothing moves when one is added. */
const smallOnes = (has: Present, first: boolean) => SMALL.filter((id) => first || (id !== 'console' && has[id]))

function unitsFor(present: Present, first: boolean) {
  const small = smallOnes(present, first).length
  return (
    small +
    (small > 0 ? GAP : 0) +
    present.servers.length * SERVER_UNITS +
    present.nasServers.length * NAS_UNITS +
    (present.ups ? UPS_UNITS : 0)
  )
}

/** Gives every device of a rack its place. The first server is at the top. */
function planRack(present: Present, units: number, first: boolean, x: number): RackPlan {
  const { servers, nasServers, ...has } = present
  const small = smallOnes(present, first)
  const top = units - small.length - (small.length > 0 ? GAP : 0)
  const room = units - unitsFor(present, first) - GAP
  const ups = Math.max(0, Math.min(UPS_SLOT, room))
  const nas = has.ups ? ups + UPS_UNITS : Math.max(0, Math.min(NAS_SLOT, room))

  const used = new Set<number>()
  const heights: RackPlan['heights'] = {}
  const place = (id: DeviceId | 'console', unit: number, size: number) => {
    heights[id] = unit * UNIT
    for (let index = 0; index < size; index++) used.add(unit + index)
  }
  small.forEach((id, index) => (id === 'console' || has[id]) && place(id, units - 1 - index, 1))
  servers.forEach((id, index) => place(id, top - (index + 1) * SERVER_UNITS, SERVER_UNITS))
  nasServers.forEach((id, index) => place(id, nas + (nasServers.length - index - 1) * NAS_UNITS, NAS_UNITS))
  if (has.ups) place('ups', ups, UPS_UNITS)

  return {
    x,
    units,
    height: units * UNIT,
    devices: [...(has.switch ? ['switch' as const] : []), ...(has.firewall ? ['firewall' as const] : []), ...servers, ...nasServers, ...(has.ups ? ['ups' as const] : [])],
    heights,
    blanks: Array.from({ length: units }, (_, unit) => unit).filter((unit) => !used.has(unit)),
  }
}

/** The devices that stand in one of the racks. */
function partOf({ servers, nasServers, firewall, switch: hasSwitch, ups }: Present, isHere: (id: DeviceId) => boolean): Present {
  return {
    servers: servers.filter(isHere),
    nasServers: nasServers.filter(isHere),
    firewall: firewall && isHere('firewall'),
    switch: hasSwitch && isHere('switch'),
    ups: ups && isHere('ups'),
  }
}

const isEmpty = ({ servers, nasServers, firewall, switch: hasSwitch, ups }: Present) =>
  servers.length + nasServers.length === 0 && !firewall && !hasSwitch && !ups

/** A rack grows when there are many devices, until the owner puts some of them into a second one. */
export function planRacks(present: Present, numbers: RackNumbers): RackRow {
  const inSecond = (id: DeviceId) => numbers[id] === SECOND
  const second = partOf(present, inSecond)
  const parts = [partOf(present, (id) => !inSecond(id)), ...(isEmpty(second) ? [] : [second])]
  const units = Math.max(USUAL_UNITS, ...parts.map((part, index) => unitsFor(part, index === 0)))
  const racks = parts.map((part, index) => planRack(part, units, index === 0, (index - (parts.length - 1) / 2) * RACK_PITCH))
  const places: RackRow['places'] = {}
  racks.forEach(({ x, devices, heights }, rack) => devices.forEach((id) => (places[id] = { rack, x, y: heights[id] ?? 0 })))
  return {
    racks,
    height: units * UNIT,
    extra: (units - USUAL_UNITS) * UNIT,
    devices: racks.flatMap(({ devices }) => devices),
    places,
    console: { rack: 0, x: racks[0].x, y: racks[0].heights.console ?? 0 },
  }
}

/** Whether a single rack would have to grow, so that a second one makes sense. */
export const needsSecond = (present: Present) => unitsFor(present, true) > USUAL_UNITS

export function usePresent(): Present {
  const servers = useComputers()
  const nasServers = useNasServers()
  const others = useApp((state) => state.integrations)
  return useMemo(() => ({ ...others, servers, nasServers }), [servers, nasServers, others])
}

export function useRackRow() {
  const present = usePresent()
  const numbers = useApp((state) => state.racks)
  return useMemo(() => planRacks(present, numbers), [present, numbers])
}

/** Measures of a device. */
export const sizeOf = (id: DeviceId) => layout[isComputer(id) ? 'server' : isNas(id) ? 'nas' : id]
