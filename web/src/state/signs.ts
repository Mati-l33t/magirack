import type { DeviceId, NeighbourId, Signs, Telemetry } from '../data/types'
import { findHost, titleOf } from './hosts'
import { dockerTitle, findDocker, shortSystemOf } from './nas'
import { isDocker, isServer, serverOf } from './route'

export const LONGEST_SIGN = 24

/** Shown for devices without a name of their own, as in the top bar. The NAS has the name of its system. */
const USUAL_SIGNS: Omit<Signs, 'nas'> = { firewall: 'pfSense', switch: 'Switch', ups: 'UPS' }
/** A single server needs no name to be told apart. */
export const USUAL_SERVER_SIGN = 'Proxmox'

export const usualSignOf = (telemetry: Telemetry, id: NeighbourId) => (id === 'nas' ? shortSystemOf(telemetry.nas) : USUAL_SIGNS[id])

export function signOf(telemetry: Telemetry, id: DeviceId) {
  if (isDocker(id)) return dockerTitle(telemetry, findDocker(telemetry, id))
  if (!isServer(id)) return telemetry.signs[id] || usualSignOf(telemetry, id)
  const host = findHost(telemetry, serverOf(id))
  if (!host || telemetry.hosts.length === 1) return host?.sign || USUAL_SERVER_SIGN
  return titleOf(host)
}
