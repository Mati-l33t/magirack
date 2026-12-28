import type { Attention } from '../data/types'
import { findHost, titleOf } from './hosts'
import { deviceOfPage, isDocker, isNas } from './route'
import { signOf } from './signs'
import { useTelemetry } from './telemetry'

function useItems(muted: boolean) {
  const items = useTelemetry((state) => state.current.attention)
  return items.filter((item) => Boolean(item.muted) === muted)
}

/** With several servers of a kind, each title tells which one it is about. Titles about a Docker server always do. */
function useNamed(items: Attention[]): Attention[] {
  const current = useTelemetry((state) => state.current)
  return items.map((item) => {
    const device = deviceOfPage(item.page)
    if (device && (isDocker(device) || (isNas(device) && current.nasServers.length > 1))) {
      return { ...item, title: `${signOf(current, device)}: ${item.title}` }
    }
    const host = current.hosts.length > 1 && findHost(current, item.host)
    return host ? { ...item, title: `${titleOf(host)}: ${item.title}` } : item
  })
}

/** Everything that needs a look, without what is muted. */
export const useAttention = () => useItems(false)

/** The same for lists about the whole rack. */
export const useRackAttention = () => useNamed(useItems(false))

export const useMutedAttention = () => useNamed(useItems(true))
