import { useMemo } from 'react'
import type { NeighbourId } from '../data/types'
import { useApp } from '../state/app'
import type { DeviceId } from '../state/app'
import { useComputers } from '../state/computers'
import { signOf } from '../state/signs'
import { useTelemetry } from '../state/telemetry'

/** Names of the devices in the rack, from the top. */
export function useNames() {
  const integrations = useApp((state) => state.integrations)
  const servers = useComputers()
  const names = useTelemetry(({ current }) => {
    const others = (ids: NeighbourId[]) => ids.filter((id) => integrations[id])
    const devices: DeviceId[] = [...others(['switch', 'firewall']), ...servers, ...others(['nas', 'ups'])]
    return JSON.stringify(devices.map((id) => [id, signOf(current, id)]))
  })
  return useMemo(() => JSON.parse(names) as [DeviceId, string][], [names])
}
