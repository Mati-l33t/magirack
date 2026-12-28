import type { DeviceId, Signs, Telemetry } from '../data/types'
import { findHost, titleOf } from './hosts'
import { findNas, usualNameOf } from './nas'
import { isBox, isServer, serverOf } from './route'

export const LONGEST_SIGN = 24

/** Shown for devices without a name of their own, as in the top bar. */
export const USUAL_SIGNS: Signs = { firewall: 'pfSense', switch: 'Switch', ups: 'UPS' }
/** A single server needs no name to be told apart. */
export const USUAL_SERVER_SIGN = 'Proxmox'

export function signOf(telemetry: Telemetry, id: DeviceId) {
  if (isBox(id)) return findNas(telemetry, id)?.sign || usualNameOf(telemetry, id)
  if (!isServer(id)) return telemetry.signs[id] || USUAL_SIGNS[id]
  const host = findHost(telemetry, serverOf(id))
  if (!host || telemetry.hosts.length === 1) return host?.sign || USUAL_SERVER_SIGN
  return titleOf(host)
}
