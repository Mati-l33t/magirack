import type { SwitchPort } from '../data/types'
import { count } from './format'

/** Even ports sit above odd ones, so each column lists the even port first. */
export const physicalOrder = (a: SwitchPort, b: SwitchPort) =>
  Math.ceil(a.number / 2) - Math.ceil(b.number / 2) || b.number - a.number

export const linkClass = ({ speed }: SwitchPort) =>
  speed === null ? 'none' : speed >= 1000 ? 'gigabit' : speed >= 100 ? 'fast' : 'slow'

export function deviceOf({ device, devices, speed }: SwitchPort) {
  if (device) return devices > 1 ? `${device} and ${count(devices - 1)} more` : device
  if (devices > 1) return `${count(devices)} devices`
  return speed === null ? 'No link' : 'Unknown device'
}
