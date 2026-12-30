import { createContext, useContext } from 'react'
import type { BoxId, NasStatus, Telemetry } from '../data/types'
import { useApp } from './app'
import { isDocker, isNas, numberOf } from './route'
import { useTelemetry } from './telemetry'

export const OPENMEDIAVAULT = 'OpenMediaVault'
export const TRUENAS = 'TrueNAS'
export const BACKUP_SERVER = 'Proxmox Backup Server'

/** Reads a NAS or a Docker server, which is missing while it is not connected. */
export const findNas = ({ nasServers, dockers }: Telemetry, id: BoxId) =>
  (isDocker(id) ? dockers : nasServers).find((server) => server.id === numberOf(id))

/** The server that a page is about. */
export const NasContext = createContext<BoxId>('nas')

export const useNasId = () => useContext(NasContext)

/** For parts of a page that only show while there is data. */
export function useNas() {
  const id = useNasId()
  return useTelemetry(({ current }) => findNas(current, id)) as NasStatus
}

export const useNasServers = () => useApp((state) => state.nasServers)
export const useDockers = () => useApp((state) => state.dockers)

/** What runs on a server. Recordings from before there was a choice do not name it. */
export const systemOf = (nas: NasStatus | undefined) => (nas ? (nas.system ?? OPENMEDIAVAULT) : '') || 'NAS'

/** The same for places with little space, such as the rack. */
export function shortSystemOf(nas: NasStatus | undefined) {
  const system = systemOf(nas)
  return { [OPENMEDIAVAULT]: 'OMV', [BACKUP_SERVER]: 'PBS' }[system] ?? system
}

/** Name on the rack when the owner has chosen none. A single server of its kind is called after what it is. */
export function usualNameOf(telemetry: Telemetry, id: BoxId) {
  const several = (isDocker(id) ? telemetry.dockers : telemetry.nasServers).length > 1
  const server = findNas(telemetry, id)
  return (several && server?.name) || (isDocker(id) ? 'Docker' : shortSystemOf(server))
}

/** What every NAS has in common, for the button that leads to all of them. */
export function useSharedSystem() {
  return useTelemetry(({ current: { nasServers } }) => {
    const systems = new Set(nasServers.map(shortSystemOf))
    return systems.size === 1 ? [...systems][0] : 'NAS'
  })
}

export function useNasSystem() {
  const id = useNasId()
  return useTelemetry(({ current }) => systemOf(findNas(current, id)))
}

/** The kind of server, as sentences call it. */
export const kindOf = (id: BoxId) => (isNas(id) ? 'NAS' : 'Docker server')
