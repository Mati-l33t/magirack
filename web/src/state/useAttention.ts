import type { Attention } from '../data/types'
import { useApp } from './app'
import { findHost, titleOf } from './hosts'
import { deviceOfPage, isDocker } from './route'
import { signOf } from './signs'
import { useTelemetry } from './telemetry'

/** Leaves out devices that are switched off in the settings. */
function useKnown(muted: boolean) {
  const items = useTelemetry((state) => state.current.attention)
  const showsStorage = useApp((state) => state.integrations.nas)
  return items.filter((item) => Boolean(item.muted) === muted && (showsStorage || !item.page.startsWith('/storage')))
}

/** With several servers, each title tells which one it is about. Titles about a Docker server always do. */
function useNamed(items: Attention[]): Attention[] {
  const current = useTelemetry((state) => state.current)
  return items.map((item) => {
    const device = deviceOfPage(item.page)
    if (device && isDocker(device)) return { ...item, title: `${signOf(current, device)}: ${item.title}` }
    const host = current.hosts.length > 1 && findHost(current, item.host)
    return host ? { ...item, title: `${titleOf(host)}: ${item.title}` } : item
  })
}

/** Everything that needs a look, without what is muted. */
export const useAttention = () => useKnown(false)

/** The same for lists about the whole rack. */
export const useRackAttention = () => useNamed(useKnown(false))

export const useMutedAttention = () => useNamed(useKnown(true))
