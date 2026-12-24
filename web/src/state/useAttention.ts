import type { Attention } from '../data/types'
import { useApp } from './app'
import { findHost, titleOf } from './hosts'
import { useTelemetry } from './telemetry'

/** Leaves out devices that are switched off in the settings. */
function useKnown(muted: boolean) {
  const items = useTelemetry((state) => state.current.attention)
  const showsStorage = useApp((state) => state.integrations.nas)
  return items.filter((item) => Boolean(item.muted) === muted && (showsStorage || !item.page.startsWith('/storage')))
}

/** With several servers, each title tells which one it is about. */
function useNamed(items: Attention[]): Attention[] {
  const current = useTelemetry((state) => state.current)
  if (current.hosts.length < 2) return items
  return items.map((item) => {
    const host = findHost(current, item.host)
    return host ? { ...item, title: `${titleOf(host)}: ${item.title}` } : item
  })
}

/** Everything that needs a look, without what is muted. */
export const useAttention = () => useKnown(false)

/** The same for lists about the whole rack. */
export const useRackAttention = () => useNamed(useKnown(false))

export const useMutedAttention = () => useNamed(useKnown(true))
