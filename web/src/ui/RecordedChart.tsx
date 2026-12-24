import type { Telemetry } from '../data/types'
import { useTelemetry } from '../state/telemetry'
import { date } from './format'
import { RangePicker } from './RangePicker'
import { LiveChart, TrendChart } from './TrendChart'
import type { Recording } from './useRecording'

/** Choice of the period, with a note while there is not enough history. */
export function RecordingToolbar({ recording: { error, since } }: { recording: Recording }) {
  const past = useTelemetry((state) => state.past)
  if (past) return null
  return (
    <div className="toolbar">
      <RangePicker />
      {error && <p className="problem">{error}</p>}
      {since !== null && !error && <p className="recorded-since">Recorded since {date(since)}</p>}
    </div>
  )
}

interface RecordedChartProps {
  recording: Recording
  /** Name of the value in the recording. */
  value: string
  label: string
  /** Reads the same value from the live data. */
  read: (sample: Telemetry) => number | null
  format: (value: number) => string
  max?: number
  min?: number
}

export function RecordedChart({ recording: { points }, value, label, read, format, max, min }: RecordedChartProps) {
  const now = useTelemetry((state) => read(state.current))
  if (points === null) return <LiveChart label={label} read={read} format={format} max={max} min={min} />
  return <TrendChart label={label} samples={points} read={(point) => point[value] ?? null} format={format} max={max} min={min} now={now ?? undefined} />
}
