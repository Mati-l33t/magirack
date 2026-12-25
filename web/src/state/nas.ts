import { createContext, useContext } from 'react'
import type { DockerId, DockerStatus, NasStatus, Telemetry } from '../data/types'
import { useApp } from './app'
import { dockerDevice, dockerOf } from './route'
import { useTelemetry } from './telemetry'

export const OPENMEDIAVAULT = 'OpenMediaVault'
export const TRUENAS = 'TrueNAS'

/** The NAS, or a Docker server, which has the same pages. */
export type NasId = 'nas' | DockerId

export const findDocker = ({ dockers }: Telemetry, id: DockerId) => dockers.find((docker) => docker.id === dockerOf(id))

export const findNas = (telemetry: Telemetry, id: NasId) => (id === 'nas' ? telemetry.nas : (findDocker(telemetry, id) ?? null))

export const mayControl = (telemetry: Telemetry, id: NasId) => (id === 'nas' ? telemetry.control.nas : (findDocker(telemetry, id)?.control ?? false))

/** Number of the server that its containers are named with. */
export const nasNumber = (id: NasId) => (id === 'nas' ? 0 : dockerOf(id))
export const nasOfNumber = (server: number): NasId => (server === 0 ? 'nas' : dockerDevice(server))

/** The server that a page is about. */
export const NasContext = createContext<NasId>('nas')

export const useNasId = () => useContext(NasContext)

/** For parts of a page that only show while there is data. */
export function useNas() {
  const id = useNasId()
  return useTelemetry(({ current }) => findNas(current, id)) as NasStatus
}

export const useDockers = () => useApp((state) => state.dockers)

/** Name of a Docker server on the rack. A single one needs none to be told apart. */
export const dockerTitle = ({ dockers }: Telemetry, docker: DockerStatus | undefined) =>
  docker?.sign || (dockers.length > 1 && docker?.name) || 'Docker'

/** What runs on the NAS. Recordings from before there was a choice do not name it. */
export const systemOf = (nas: NasStatus | null) => (nas ? (nas.system ?? OPENMEDIAVAULT) : '') || 'NAS'

/** The same for places with little space, such as the rack. */
export function shortSystemOf(nas: NasStatus | null) {
  const system = systemOf(nas)
  return system === OPENMEDIAVAULT ? 'OMV' : system
}

export function useNasSystem() {
  const id = useNasId()
  return useTelemetry(({ current }) => systemOf(findNas(current, id)))
}

export const useShortNasSystem = () => useTelemetry(({ current }) => shortSystemOf(current.nas))
