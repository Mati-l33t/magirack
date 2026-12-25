import { EMPTY_HOST } from '../data/empty'
import type { DeviceId, DockerId, DockerStatus, HostStatus, ServerId, Telemetry } from '../data/types'
import { useMemo } from 'react'
import { findHost, useServers } from './hosts'
import { findDocker, useDockers } from './nas'
import { dockerDevice, isDocker, isServer, serverOf } from './route'

/** A Proxmox or a Docker server. They look the same in the rack. */
export type ComputerId = ServerId | DockerId

export const isComputer = (device: DeviceId): device is ComputerId => isServer(device) || isDocker(device)

const asHost = (docker: DockerStatus): HostStatus => ({
  ...EMPTY_HOST,
  id: dockerDevice(docker.id),
  name: docker.name,
  problem: docker.problem,
  cpu: docker.cpu ?? 0,
  cpuTemperatures: docker.temperature === null ? [] : [docker.temperature],
  memoryUsed: docker.memoryUsed,
  memoryTotal: docker.memoryTotal,
  disks: docker.disks,
})

/** The rack reads the values on every frame, and a sample never changes. */
const known = new WeakMap<DockerStatus, HostStatus>()

function readDocker(docker: DockerStatus) {
  const host = known.get(docker) ?? asHost(docker)
  known.set(docker, host)
  return host
}

/** What the rack shows of a computer, or nothing while it is not connected. */
export function findComputer(telemetry: Telemetry, id: ComputerId): HostStatus | undefined {
  if (isServer(id)) return findHost(telemetry, serverOf(id))
  const docker = findDocker(telemetry, id)
  return docker && readDocker(docker)
}

export const readComputer = (telemetry: Telemetry, id: ComputerId) => findComputer(telemetry, id) ?? EMPTY_HOST

/** The computers in the rack from the top, with a place for the first server until it is connected. */
export function useComputers(): ComputerId[] {
  const servers = useServers()
  const dockers = useDockers()
  return useMemo(() => [...servers, ...dockers], [servers, dockers])
}
