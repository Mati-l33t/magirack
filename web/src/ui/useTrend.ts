import { source } from '../data/source'
import type { HistoryPoint, Telemetry } from '../data/types'
import { useApp } from '../state/app'
import { findGuest, findHost, useHostId } from '../state/hosts'
import { useTelemetry } from '../state/telemetry'
import { useRequest } from '../state/useRequest'

const REFRESH_SECONDS = 60
const NOTHING: HistoryPoint[] = []

/** Every sample has the values of all servers and guests, so a guest is found wherever it runs. */
function livePoint(sample: Telemetry, host: string, guestKey: string | null): HistoryPoint {
  const { time } = sample
  if (guestKey === null) {
    const found = findHost(sample, host)
    const known = found && !found.problem
    return { time, cpu: known ? found.cpu : null, memoryUsed: known ? found.memoryUsed : null, received: null, sent: null }
  }
  const { cpu = null, memoryUsed = null, received = null, sent = null } = findGuest(sample, guestKey) ?? {}
  return { time, cpu, memoryUsed, received, sent }
}

/** History of the server of this page, or of one guest, for the period chosen in the charts. */
export function useTrend(guestKey: string | null) {
  const host = useHostId()
  const chosen = useApp((state) => state.range)
  const { history, window, past } = useTelemetry()
  // The charts of Proxmox end now, so a time in the past has its own.
  const range = past ? 'live' : chosen
  const { data, error } = useRequest(
    `${guestKey === null ? `host ${host}` : `guest ${guestKey}`} ${range}`,
    async () => {
      if (range === 'live') return NOTHING
      return guestKey === null ? source.hostHistory(host, range) : source.guestHistory(guestKey, range)
    },
    REFRESH_SECONDS,
  )

  if (range === 'live') return { samples: history.map((sample) => livePoint(sample, host, guestKey)), span: window, error: null }
  return { samples: data ?? NOTHING, span: undefined, error }
}
