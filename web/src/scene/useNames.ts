import { useMemo } from 'react'
import type { DeviceId } from '../data/types'
import { signOf } from '../state/signs'
import { useTelemetry } from '../state/telemetry'
import { useRackPlan } from './rackLayout'

/** Names of the devices in the rack, from the top. */
export function useNames() {
  const { devices } = useRackPlan()
  const names = useTelemetry(({ current }) => JSON.stringify(devices.map((id) => [id, signOf(current, id)])))
  return useMemo(() => JSON.parse(names) as [DeviceId, string][], [names])
}
