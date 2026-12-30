import { useMemo } from 'react'
import type { DeviceId } from '../data/types'
import { signOf } from '../state/signs'
import { useTelemetry } from '../state/telemetry'
import { useRackRow } from './rackLayout'

/** Names of the devices, rack by rack from the top. */
export function useNames() {
  const { devices } = useRackRow()
  const names = useTelemetry(({ current }) => JSON.stringify(devices.map((id) => [id, signOf(current, id)])))
  return useMemo(() => JSON.parse(names) as [DeviceId, string][], [names])
}
