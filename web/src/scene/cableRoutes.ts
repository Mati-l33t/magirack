import type { ComputerId } from '../state/computers'
import { hang, looseness } from './hang'
import layout from './layout.json'
import type { Position } from './parts'
import type { Present, RackPlan } from './rackLayout'

/** The points that each cable passes. x is to the right, seen from the front, and z is 0 at the front of the rack. */

const { rack, strip, floorBox, firewall, switch: switchSpec } = layout

/** Outer face of the posts, and the back of the rear posts. */
const OUTSIDE = rack.innerWidth / 2 + rack.postWidth
const POST_BACK = -rack.depth - 0.045
const POST_FRONT = -rack.depth + 0.4
/** The cables run along the left side of the rack, next to each other, and along the right side. */
export const SIDE = OUTSIDE + 0.07
export const LANE = 0.062
/** Where a cable leaves the boot of its plug. */
export const BOOT = 0.23
const MAINS_BOOT = 0.32
/** Where a strap holds the cables on the front. */
export const STRAP = -1.55
/** Height of a cable that lies on the floor. */
const GROUND = -0.4

export const at = ([x, y, z]: Position, height: number, forward = 0): Position => [x, y + height, z + forward]

/** Measures of the outlet in the floor. The cables go into its half with the brushes. */
export const FLOOR_BOX = { x: 3.36, z: -9.3 }
const OPENING = { x: FLOOR_BOX.x - floorBox.size[0] / 2 + 0.17, width: floorBox.size[0] / 2 - 0.26, z: FLOOR_BOX.z }

/** From the lower end of the right side over the floor and into the outlet. The place counts from 0 to 1 along its opening. */
function intoFloor([x, , z]: Position, place: number, layer = 0): Position[] {
  const end = OPENING.x + place * OPENING.width
  const lying = GROUND + layer
  return [
    [x, lying + 0.09, z - 0.35],
    [x * 0.8 + end * 0.2, lying, z - 0.95],
    [x * 0.35 + end * 0.65, lying + 0.01, OPENING.z + 0.75],
    [end, lying + 0.16, OPENING.z + 0.26],
    [end, lying + 0.1, OPENING.z + 0.05],
    [end, GROUND - 0.2, OPENING.z],
  ]
}

/** Where a cable that comes around a rear post passes through its ring. */
export const ringAt = (height: number): Position => [-(rack.innerWidth / 2 + rack.postWidth / 2) - 0.01, height + 0.12, POST_BACK - 0.16]

/** Last part of a network cable: from the side of the rack to the socket on the back of a device. */
function toSocket(side: number, height: number, depth: number, socket: number[]): Position[] {
  const back = -depth
  const plug: Position[] = [
    [socket[0], height + socket[1], back - BOOT],
    [socket[0], height + socket[1], back - 0.06],
  ]
  if (back - BOOT - 0.3 > POST_FRONT) {
    // There is room in front of the post. The cable goes in above the rail that holds the device.
    return [
      [side + 0.05, height + 0.44, back - 0.12],
      [-2.44, height + 0.45, back - 0.42],
      [-2.14, height + 0.38, back - 0.58],
      [socket[0], height + socket[1] + 0.03, back - 0.46],
      ...plug,
    ]
  }
  const ring = ringAt(height)
  return [
    [side, height + 0.2, POST_FRONT - 0.1],
    [side + 0.03, height + 0.14, POST_BACK - 0.04],
    ring,
    [-2.14, height + 0.09, POST_BACK - 0.13],
    [socket[0] - 0.02, height + 0.11, POST_BACK + 0.16],
    ...plug,
  ]
}

/** From a socket at the front, around the left side of the rack, to the back of a device. It hangs between the places that hold it. */
export function sideRoute(port: Position, from: number, to: number, { depth, rear }: { depth: number; rear: { network: number[] } }, lane: number): Position[] {
  const side = -SIDE - lane * LANE
  const out = 0.3 + lane * LANE
  const loose = looseness(lane)
  const bend: Position = [port[0] - 0.12, from + port[1] - 0.06, out + 0.03]
  const strap: Position = [STRAP, from - 0.01, out]
  const corner: Position = [side + 0.1, from - 0.12, 0.18]
  const front: Position = [side, to + 0.34, -1]
  const end: Position = [side, to + 0.4, -depth + 0.35]
  return [
    at(port, from, 0.06),
    at(port, from, BOOT),
    bend,
    ...hang(bend, strap, 0.05 + loose * 0.05, 2),
    strap,
    ...hang(strap, corner, 0.05, 1),
    corner,
    [side, from - 0.55, -0.26],
    [side, (from + to) / 2 + 0.1, -0.31],
    [side, to + 0.68, -0.38],
    [side, to + 0.44, -0.62],
    front,
    ...hang(front, end, 0.16 + loose * 0.12),
    end,
    ...toSocket(side, to, depth, rear.network),
  ]
}

/** Between the switch and the firewall on the front. */
export const linkRoute = (uplink: Position, switchHeight: number, port: Position, firewallHeight: number): Position[] => [
  at(uplink, switchHeight, 0.06),
  at(uplink, switchHeight, BOOT),
  [uplink[0] * 0.7 + port[0] * 0.3, switchHeight + uplink[1] - 0.12, 0.38],
  [uplink[0] * 0.25 + port[0] * 0.75, firewallHeight + port[1] - 0.06, 0.4],
  at(port, firewallHeight, BOOT),
  at(port, firewallHeight, 0.06),
]

/** Where the cables on the right side turn down. */
const DOWN = -6.62

/** From the firewall along the right side into the floor: the line to the internet. */
export function internetRoute(port: Position, height: number): Position[] {
  const bend: Position = [port[0] + 0.12, height + port[1] - 0.06, 0.33]
  const edge: Position = [2.1, height + 0.06, 0.26]
  const front: Position = [SIDE, height + 0.03, -0.3]
  const end: Position = [SIDE, height - 0.2, DOWN + 0.55]
  const low: Position = [SIDE, 0, DOWN - 0.2]
  return [
    at(port, height, 0.06),
    at(port, height, BOOT),
    bend,
    ...hang(bend, edge, 0.15),
    edge,
    [SIDE - 0.08, height + 0.05, 0.12],
    front,
    ...hang(front, end, 0.32),
    end,
    [SIDE, height - 0.62, DOWN - 0.04],
    [SIDE, height * 0.45, DOWN - 0.1],
    low,
    ...intoFloor(low, 0),
  ]
}

const STACK = 3
const PATCH_PITCH = 0.05
/** Outer lane, next to the line to the internet. */
const PATCH_SIDE = SIDE + 0.06

/** Side by side in threes, the next three on top of them. */
const patchPlace = (index: number) => ({ lane: (index % STACK) * PATCH_PITCH, row: Math.floor(index / STACK) * PATCH_PITCH })

/** From the switch along the right side into the floor: everything that is not in the rack. */
export function patchRoute(port: Position, height: number, index: number, count: number): Position[] {
  const { lane, row } = patchPlace(index)
  const loose = looseness(index)
  const side = PATCH_SIDE + row
  const level = height + 0.04 - lane
  const down = DOWN + 0.12 - lane
  const bend: Position = [port[0] + 0.12, height + port[1] - 0.05, 0.31 + row]
  const edge: Position = [2.1, level, 0.28 + row]
  const front: Position = [side, level - 0.02, -0.3]
  const end: Position = [side, level - 0.1, down + 0.5]
  const low: Position = [side, 0.05, down - 0.12]
  return [
    at(port, height, 0.06),
    at(port, height, BOOT),
    bend,
    ...hang(bend, edge, 0.03 + loose * 0.07),
    edge,
    [side - 0.1, level, 0.14 + row],
    front,
    ...hang(front, end, 0.2 + loose * 0.16),
    end,
    [side, level - 0.55, down - 0.02],
    [side, height * 0.5, down - 0.06],
    low,
    ...intoFloor([side + (loose - 0.5) * 0.1, 0, down - 0.12 - lane], (index + 1) / count, row * 0.6),
  ]
}

/** Strap around the cables on the right side. */
export function patchStrap(height: number, count: number): { at: Position; size: Position } {
  const rows = Math.ceil(count / STACK)
  const across = rows * PATCH_PITCH + 0.02
  const along = Math.min(count, STACK) * PATCH_PITCH + 0.02
  return {
    at: [PATCH_SIDE + ((rows - 1) * PATCH_PITCH) / 2, height * 0.5, DOWN + 0.06 - along / 2 + PATCH_PITCH / 2],
    size: [across, 0.1, along],
  }
}

/** The power strip stands behind the right side, next to the rear post. Its front looks to the back. */
export const STRIP = { x: OUTSIDE + strip.width / 2 + 0.03, front: -rack.depth - 0.02 }

/** Heights of the outlets that are in reach, from the top. The main switch covers the uppermost one. */
const outletHeights = (units: number) =>
  Array.from({ length: units }, (_, unit) => strip.outlets.map((outlet) => unit * layout.rackUnit + outlet))
    .flat()
    .sort((a, b) => b - a)
    .slice(1)

export interface PowerCord {
  inlet: Position
  outlet: Position
  points: Position[]
}

/** Cords from the devices to the nearest free outlets of the strip. */
export function powerCords({ units, heights }: Pick<RackPlan, 'units' | 'heights'>, servers: ComputerId[], has: Present): PowerCord[] {
  const devices = [
    { ...layout.console, height: heights.console },
    ...(has.switch ? [{ ...switchSpec, height: heights.switch }] : []),
    ...(has.firewall ? [{ ...firewall, height: heights.firewall }] : []),
    ...servers.map((id) => ({ ...layout.server, height: heights[id] })),
    ...(has.nas ? [{ ...layout.nas, height: heights.nas }] : []),
    ...(has.ups ? [{ ...layout.ups, height: heights.ups }] : []),
  ]
  const inlets = devices
    .flatMap(({ height, depth, rear }) => rear.power.map(([x, y]): Position => [x, height + y, -depth]))
    .sort((a, b) => b[1] - a[1])

  const free = outletHeights(units)
  return inlets.map((inlet, index) => {
    // Every cord below needs an outlet too, so none may take one that is too low.
    const reachable = free.slice(0, free.length - (inlets.length - index - 1))
    const wanted = inlet[1] - 0.06
    const height = reachable.reduce((best, one) => (Math.abs(one - wanted) < Math.abs(best - wanted) ? one : best))
    // The order stays the same from top to bottom, so the cords do not cross.
    free.splice(0, free.indexOf(height) + 1)
    const outlet: Position = [STRIP.x, height, STRIP.front]
    return { inlet, outlet, points: cordRoute(inlet, outlet, index) }
  })
}

function cordRoute(inlet: Position, outlet: Position, index: number): Position[] {
  const [x, y, z] = inlet
  const loose = looseness(index)
  const behind = POST_BACK - 0.36 - loose * 0.14
  const deep = z - MAINS_BOOT < POST_FRONT + 0.4
  const inside: Position = [2.02, y - 0.1, POST_FRONT - 0.05]
  const start: Position = [x + 0.02, y - 0.05, z - MAINS_BOOT - 0.3]
  const around = Math.min(y - 0.12, outlet[1]) - 0.04 - loose * 0.08
  return [
    at(inlet, 0, -0.05),
    at(inlet, 0, -MAINS_BOOT),
    ...(deep ? [] : [start, ...hang(start, inside, 0.03 + loose * 0.03), inside]),
    [2.06, y - 0.12, POST_BACK - 0.02],
    [2.32, around, behind],
    [2.66, (around + outlet[1]) / 2 - 0.02, behind - 0.06],
    at(outlet, 0, -MAINS_BOOT - 0.1),
    at(outlet, 0, -0.05),
  ]
}

/** From the lower end of the power strip into the floor. */
export function mainsRoute(): Position[] {
  const x = STRIP.x
  const z = STRIP.front + strip.depth / 2
  return [
    [x, -0.1, z],
    [x, -0.22, z - 0.02],
    ...intoFloor([x + 0.02, 0, z], 0.5, 0.1).slice(1),
  ]
}
