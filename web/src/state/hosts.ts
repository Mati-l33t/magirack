import { createContext, useContext } from 'react'
import { EMPTY_HOST } from '../data/empty'
import type { DeviceId, HostStatus, ServerId, Telemetry } from '../data/types'
import { useApp } from './app'
import { dockerOf, isDocker, isServer, serverOf } from './route'
import { useTelemetry } from './telemetry'

export const findHost = ({ hosts }: Telemetry, id: string) => hosts.find((host) => host.id === id)

export const findGuest = ({ hosts }: Telemetry, key: string | null) =>
  hosts.flatMap(({ guests }) => guests).find((guest) => guest.key === key)

export const titleOf = ({ sign, name }: HostStatus) => sign || name

/** ID of the server that a page is about. */
export const HostContext = createContext('')

export const useHostId = () => useContext(HostContext)

/** The server that a page is about, or an empty one while there is no data. */
export function useHost() {
  const id = useHostId()
  return useTelemetry(({ current }) => findHost(current, id)) ?? EMPTY_HOST
}

const NO_SERVER: ServerId[] = ['server/']

/** The Proxmox servers in the rack. It keeps a place for the first one until it is connected, or until there are Docker servers. */
export const useServers = () => useApp(({ servers, dockers }) => (servers.length > 0 || dockers.length > 0 ? servers : NO_SERVER))

/** The opened server, or null when the page is about something else. */
export function useOpenedHost() {
  const device = useApp((state) => state.selected)
  const id = device && isServer(device) ? serverOf(device) : null
  return useTelemetry(({ current }) => (id === null ? undefined : findHost(current, id))) ?? null
}

/** Why there is no fresh data from a device, or null. */
export function problemOf({ current, problem }: { current: Telemetry; problem: HostStatus['problem'] }, id: DeviceId) {
  if (problem) return problem
  if (isServer(id)) return findHost(current, serverOf(id))?.problem ?? null
  if (isDocker(id)) return current.dockers.find((docker) => docker.id === dockerOf(id))?.problem ?? null
  return current[id]?.problem ?? null
}

function addUp(hosts: HostStatus[]) {
  const sum = (values: number[]) => values.reduce((total, value) => total + value, 0)
  const online = hosts.filter(({ problem }) => !problem)
  const guests = hosts.flatMap((host) => host.guests)
  const temperatures = hosts.flatMap(({ cpuTemperatures }) => cpuTemperatures)
  const watts = hosts.flatMap(({ power }) => power ?? [])
  return {
    cpu: online.length > 0 ? sum(online.map(({ cpu }) => cpu)) / online.length : 0,
    memoryUsed: sum(online.map(({ memoryUsed }) => memoryUsed)),
    memoryTotal: sum(online.map(({ memoryTotal }) => memoryTotal)),
    hottest: temperatures.length > 0 ? Math.max(...temperatures) : null,
    power: watts.length > 0 ? sum(watts) : null,
    running: online.flatMap((host) => host.guests).filter(({ running }) => running).length,
    guests: guests.length,
  }
}

const summaries = new WeakMap<HostStatus[], ReturnType<typeof addUp>>()

/** All servers taken together. Values that no server reports are null. A sample never changes, so it is added up only once. */
export function summarize(hosts: HostStatus[]) {
  const known = summaries.get(hosts) ?? addUp(hosts)
  summaries.set(hosts, known)
  return known
}
