import type { Telemetry } from '../data/types'

/** Number of bars. */
const COUNT = 60
/** The server measures less often while nobody watches. Only a longer pause is missing data. */
const LONGEST_PAUSE = 30

export interface Slot {
  key: number
  /** Null when nothing was measured. */
  value: number | null
}

/** Averages over fixed periods, so that each bar keeps its height on its way to the left. */
export function courseOf(history: Telemetry[], window: number, read: (sample: Telemetry) => number | null): Slot[] {
  if (history.length === 0) return []
  const step = window / COUNT
  const longestPause = Math.max(LONGEST_PAUSE, step)
  const first = Math.floor(history[history.length - 1].time / step) - COUNT + 1
  const sums = Array.from({ length: COUNT }, () => ({ total: 0, count: 0 }))
  for (const sample of history) {
    const value = read(sample)
    const sum = sums[Math.floor(sample.time / step) - first]
    if (value === null || !sum) continue
    sum.total += value
    sum.count += 1
  }

  let known: number | null = null
  let pause = 0
  return sums.map(({ total, count }, index) => {
    pause = count > 0 ? 0 : pause + step
    if (count > 0) known = total / count
    return { key: first + index, value: pause < longestPause ? known : null }
  })
}

/** Seconds since the period of a slot. */
export const slotAge = (slots: Slot[], index: number, window: number) => ((slots.length - 1 - index) * window) / COUNT
