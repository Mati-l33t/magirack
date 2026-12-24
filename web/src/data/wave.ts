const TAU = 2 * Math.PI

/** A calm, uneven movement between 0 and 1 for the demo. Different seeds give different movements. */
export function wave(time: number, seed: number, period: number) {
  const slow = Math.sin((TAU * time) / period + seed * 1.7)
  const medium = Math.sin((TAU * time) / (period * 0.37) + seed * 4.1)
  const fast = Math.sin((TAU * time) / (period * 0.11) + seed * 7.3)
  return 0.5 + 0.5 * (0.55 * slow + 0.3 * medium + 0.15 * fast)
}
