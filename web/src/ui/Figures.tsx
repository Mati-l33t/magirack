import type { CSSProperties } from 'react'
import type { Slot } from './course'

/** Width of a bar and the gap next to it, in pixels. The styles use the same. */
export const BAR_PITCH = 4
/** Height of the lowest bar, so that it stays visible. */
const LOWEST = { fromZero: 0.08, around: 0.3 }

/** Which values the bottom and the top of the bars stand for. */
export interface CourseRange {
  /** Smallest difference that fills the height, so that a calm value stays calm. */
  span: number
  /** The bars start at zero. Otherwise they show the changes around the average. */
  fromZero?: boolean
}

interface CourseProps extends CourseRange {
  slots: Slot[]
  /** Index of the slot under the pointer. */
  picked: number | null
}

/** Course of the last minutes. The newest value is at the right end, and as many older ones as fit are left of it. */
export function Course({ slots, span, fromZero = false, picked }: CourseProps) {
  const known = slots.flatMap(({ value }) => value ?? [])
  const [low, high] = [fromZero ? 0 : Math.min(...known), Math.max(...known)]
  const range = Math.max(high - low, span)
  const bottom = fromZero ? 0 : (low + high - range) / 2
  const lowest = fromZero ? LOWEST.fromZero : LOWEST.around
  const levelOf = (value: number) => lowest + ((value - bottom) / range) * (1 - lowest)
  return (
    <div className="course">
      {slots.map(({ key, value }, index) => (
        <i
          key={key}
          data-missing={value === null}
          data-picked={index === picked}
          style={value === null ? undefined : ({ '--level': levelOf(value).toFixed(3) } as CSSProperties)}
        />
      ))}
    </div>
  )
}

/** Where a value stands between empty and full. The range above the limit is red. */
export function Scale({ ratio, limit }: { ratio: number; limit?: number }) {
  const level = Math.min(1, Math.max(0, ratio))
  return (
    <div className="scale" data-over={limit !== undefined && level >= limit} style={{ '--level': level, '--limit': limit } as CSSProperties}>
      <i />
      <span>
        <i />
        <b />
      </span>
    </div>
  )
}

const ROW = 18
const MOST_ROWS = 3

/** One block for each thing that can be in use. When there are too many, each block stands for several. */
export function Seats({ used, total }: { used: number; total: number }) {
  const count = Math.min(total, ROW * MOST_ROWS)
  const rows = Math.max(1, Math.ceil(count / ROW))
  // Only full when everything is in use.
  const lit = Math.floor((used / (total || 1)) * count)
  return (
    <div className="seats" data-rows={rows} style={{ '--columns': Math.ceil(count / rows) } as CSSProperties}>
      {Array.from({ length: count }, (_, index) => (
        <i key={index} data-lit={index < lit} />
      ))}
    </div>
  )
}
