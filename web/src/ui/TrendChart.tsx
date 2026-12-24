import { useId, useState } from 'react'
import type { KeyboardEvent, PointerEvent } from 'react'
import type { Telemetry } from '../data/types'
import { LIVE_WINDOW, useTelemetry } from '../state/telemetry'
import { moment } from './format'
import { Reading } from './Reading'

interface Sample {
  time: number
}

interface TrendChartProps<T extends Sample> {
  label: string
  samples: T[]
  /** Returns null when the value is missing at that time. */
  read: (sample: T) => number | null
  format: (value: number) => string
  /** Seconds covered by the chart. Left out, the samples decide. */
  span?: number
  /** Fixed top of the scale. Left out, the scale follows the data. */
  max?: number
  /** Fixed bottom of the scale. Left out, it is zero. */
  min?: number
  /** Current value, when the last sample is older than that. */
  now?: number
}

const WIDTH = 300
const HEIGHT = 64
/** A pause this many times longer than usual counts as missing data. */
const GAP = 4
/** Shorter pauses are normal, because the server works less while nobody watches. */
const SHORTEST_GAP = 30

function roundUp(value: number) {
  const magnitude = 10 ** Math.floor(Math.log10(Math.max(value, 0.001)))
  return ([1, 2, 5, 10].find((step) => step * magnitude >= value) ?? 10) * magnitude
}

function usualStep(times: number[]) {
  const steps = times.slice(1).map((time, index) => time - times[index])
  return steps.sort((a, b) => a - b)[Math.floor(steps.length / 2)] ?? 0
}

export function TrendChart<T extends Sample>({ label, samples, read, format, span, max, min = 0, now }: TrendChartProps<T>) {
  const [cursor, setCursor] = useState<number | null>(null)
  const id = useId()

  const points = samples.flatMap((sample) => {
    const value = read(sample)
    return value === null ? [] : [{ time: sample.time, value }]
  })
  if (points.length === 0) {
    return (
      <figure className="trend">
        <figcaption>
          <span>{label}</span>
          {now !== undefined && (
            <strong>
              <Reading text={format(now)} />
            </strong>
          )}
        </figcaption>
        <div className="trend-plot trend-empty">No data for this period</div>
      </figure>
    )
  }

  const last = points.length - 1
  const end = samples[samples.length - 1].time
  const length = span ?? Math.max(1, end - samples[0].time)
  const values = points.map(({ value }) => value)
  const top = max ?? roundUp(Math.max(...values))
  const position = (index: number) => 1 - (end - points[index].time) / length
  const y = (value: number) => HEIGHT - ((Math.max(min, Math.min(value, top)) - min) / (top - min)) * HEIGHT

  // Missing data splits the line instead of being drawn as zero.
  const gap = Math.max(SHORTEST_GAP, usualStep(points.map(({ time }) => time)) * GAP)
  const runs: number[][] = []
  points.forEach(({ time }, index) => {
    if (index === 0 || time - points[index - 1].time > gap) runs.push([])
    runs[runs.length - 1].push(index)
  })
  const x = (index: number) => (position(index) * WIDTH).toFixed(1)
  const line = (run: number[]) => run.map((index, order) => `${order ? 'L' : 'M'}${x(index)} ${y(points[index].value).toFixed(1)}`).join('')

  const marker = Math.min(cursor ?? last, last)
  const age = Math.round(end - points[marker].time)
  const live = length <= LIVE_WINDOW
  const when = live ? (age === 0 ? 'now' : `${age} s ago`) : moment(points[marker].time)

  const follow = (event: PointerEvent<HTMLDivElement>) => {
    const bounds = event.currentTarget.getBoundingClientRect()
    const ratio = (event.clientX - bounds.left) / bounds.width
    const distances = points.map((_, index) => Math.abs(position(index) - ratio))
    setCursor(distances.indexOf(Math.min(...distances)))
  }
  const move = (event: KeyboardEvent) => {
    const change = { ArrowLeft: -1, ArrowRight: 1 }[event.key]
    if (!change) return
    event.preventDefault()
    setCursor(Math.min(last, Math.max(0, marker + change)))
  }

  return (
    <figure className="trend">
      <figcaption>
        <span>{label}</span>
        <strong>
          <Reading text={format(now ?? values[last])} />
        </strong>
      </figcaption>
      <div
        className="trend-plot"
        tabIndex={0}
        role="img"
        aria-label={`${label}: now ${format(now ?? values[last])}, lowest ${format(Math.min(...values))}, highest ${format(Math.max(...values))}`}
        onPointerMove={follow}
        onPointerLeave={() => setCursor(null)}
        onKeyDown={move}
        onBlur={() => setCursor(null)}
      >
        <svg viewBox={`0 0 ${WIDTH} ${HEIGHT}`} preserveAspectRatio="none" aria-hidden="true">
          <defs>
            <linearGradient id={`${id}line`} gradientUnits="userSpaceOnUse" x1="0" x2={WIDTH}>
              <stop className="trend-old" offset="0" />
              <stop className="trend-new" offset="0.75" />
            </linearGradient>
            <linearGradient id={`${id}area`} gradientUnits="userSpaceOnUse" x1="0" x2="0" y1="0" y2={HEIGHT}>
              <stop className="trend-high" offset="0" />
              <stop className="trend-low" offset="1" />
            </linearGradient>
          </defs>
          {runs.map((run) => (
            <g key={run[0]}>
              <path fill={`url(#${id}area)`} d={`${line(run)}L${x(run[run.length - 1])} ${HEIGHT}L${x(run[0])} ${HEIGHT}Z`} />
              <path className="trend-line" stroke={`url(#${id}line)`} d={line(run)} />
            </g>
          ))}
        </svg>
        <span className="trend-scale">{format(top)}</span>
        {min > 0 && <span className="trend-scale trend-bottom">{format(min)}</span>}
        {cursor !== null && <span className="trend-cursor" style={{ left: `${position(marker) * 100}%` }} />}
        {(live || cursor !== null) && (
          <span className="trend-dot" style={{ left: `${position(marker) * 100}%`, top: `${(y(points[marker].value) / HEIGHT) * 100}%` }} />
        )}
        {cursor !== null && (
          <span className="trend-tip" style={{ left: `${Math.min(82, Math.max(18, position(marker) * 100))}%` }}>
            <strong>{format(points[marker].value)}</strong> {when}
          </span>
        )}
      </div>
    </figure>
  )
}

type LiveChartProps = Omit<TrendChartProps<Telemetry>, 'samples' | 'span' | 'now'>

/** Chart of the last minutes, or of what led to a time in the past. */
export function LiveChart(props: LiveChartProps) {
  const samples = useTelemetry((state) => state.history)
  const window = useTelemetry((state) => state.window)
  return <TrendChart {...props} samples={samples} span={window} />
}
