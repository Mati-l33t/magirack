import { useId } from 'react'
import { useApp } from '../state/app'
import type { Range } from '../state/app'
import { useTelemetry } from '../state/telemetry'

const RANGES: { id: Range; name: string }[] = [
  { id: 'live', name: 'Live' },
  { id: 'hour', name: 'Hour' },
  { id: 'day', name: 'Day' },
  { id: 'week', name: 'Week' },
  { id: 'month', name: 'Month' },
  { id: 'year', name: 'Year' },
]

export function RangePicker() {
  const { range, setRange } = useApp()
  const group = useId()
  const past = useTelemetry((state) => state.past)
  if (past) return null
  return (
    <div className="segments range-picker" role="radiogroup" aria-label="Period shown in the charts">
      {RANGES.map(({ id, name }) => (
        <label key={id}>
          <input type="radio" name={group} checked={range === id} onChange={() => setRange(id)} />
          <span>{name}</span>
        </label>
      ))}
    </div>
  )
}
