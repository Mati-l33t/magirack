import { source } from '../data/source'
import type { StoredRange } from '../data/source'
import type { RecordedPoint } from '../data/types'
import { useApp } from '../state/app'
import { useTelemetry } from '../state/telemetry'
import { useRequest } from '../state/useRequest'

const REFRESH_SECONDS = 60
const DAY = 86_400
const DAYS: Record<StoredRange, number> = { hour: 1 / 24, day: 1, week: 7, month: 30, year: 365 }

export interface Recording {
  /** Null while the charts show live data. */
  points: RecordedPoint[] | null
  error: string | null
  /** Set when the recording is shorter than the chosen range. */
  since: number | null
}

/** What MagiRack recorded about a device, for the period chosen in the charts. */
export function useRecording(device: string): Recording {
  const past = useTelemetry((state) => state.past)
  const chosen = useApp((state) => state.range)
  const range = past ? 'live' : chosen
  const { data, error } = useRequest(
    `recorded ${device} ${range}`,
    async () => {
      if (range === 'live') return null
      const points = await source.recorded(device, range)
      const length = DAYS[range] * DAY
      const begin = points[0]?.time ?? Date.now() / 1000
      return { points, since: Date.now() / 1000 - begin < length * 0.85 ? begin : null }
    },
    REFRESH_SECONDS,
  )
  return range === 'live' ? { points: null, error: null, since: null } : { points: data?.points ?? [], error, since: data?.since ?? null }
}
