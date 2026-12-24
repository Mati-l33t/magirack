import type { Position } from './parts'

/** Points of a cable that hangs loosely between two places, without the places themselves. */
export function hang(from: Position, to: Position, sag: number, count = 3): Position[] {
  return Array.from({ length: count }, (_, index) => {
    const along = (index + 1) / (count + 1)
    const [x, y, z] = from.map((start, axis) => start + (to[axis] - start) * along)
    return [x, y - sag * 4 * along * (1 - along), z]
  })
}

/** Repeatable difference between 0 and 1, because no two cables hang alike. */
export const looseness = (index: number) => 0.5 + 0.5 * Math.sin(index * 2.4 + 1)
