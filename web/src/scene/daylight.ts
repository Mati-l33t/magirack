import { MathUtils } from 'three'

/**
 * How a lamp of the room comes on: its share of the full light, from the progress of all lamps. Both go from 0 to 1.
 * They come on after the theme has changed, and when somebody starts to type on the sign-in page.
 */
export type Entry = (progress: number) => number

/** Rises evenly between two moments. */
export const rising =
  (from: number, to: number, least = 0): Entry =>
  (progress) =>
    MathUtils.lerp(least, 1, MathUtils.smootherstep(progress, from, to))

const IGNITION = 0.24
/** Brightness of the first blink and of the moment after it. */
const BLINK = { bright: 0.5, dim: 0.16 }

/** Blinks once before it burns, like an old tube. Never faster: quick flashes of a whole room can cause seizures. */
export const igniting =
  (from: number): Entry =>
  (progress) => {
    const own = MathUtils.clamp((progress - from) / IGNITION, 0, 1)
    if (own < 0.2) return BLINK.bright * MathUtils.smoothstep(own, 0, 0.12)
    if (own < 0.45) return MathUtils.lerp(BLINK.bright, BLINK.dim, MathUtils.smoothstep(own, 0.2, 0.32))
    return MathUtils.lerp(BLINK.dim, 1, MathUtils.smoothstep(own, 0.45, 1))
  }

/** The light strips and the logo of the rack are the first lights in the dark. */
export const STRIPS = rising(0.05, 0.45)
