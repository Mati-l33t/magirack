import { flushSync } from 'react-dom'
import { create } from 'zustand'
import { useApp } from './app'
import type { Theme } from './app'
import { prefersReducedMotion } from './motion'

/**
 * Day and night. A picture of the old theme stays on the page until the rack is drawn in the new one. Then a ring of
 * light uncovers it: daylight grows out of the pressed button, or goes back into it. The styles are in theme-change.css.
 *
 * Nothing is painted while the ring moves, because phones cannot repaint a whole page for every picture. The page in
 * daylight is seen through a round window that is scaled, and is itself scaled the other way, so it stands still.
 */

interface ThemeChange {
  /** The theme that comes, from the press of the button until the lamps of the room have settled. */
  next: Theme | null
}

export const useThemeChange = create<ThemeChange>(() => ({ next: null }))

/** How long the lamps of the room need after the change. */
const LIGHTS_MS = 2800
/** The page does not wait longer than this for the rack to be prepared, and to be drawn. */
const PATIENCE_MS = { prepare: 4000, draw: 2500 }
const WAVE_MS: Record<Theme, number> = { light: 1350, dark: 1100 }
/** The new page gets this time to be painted before the ring sets off. */
const WAVE_DELAY_MS = 80
/** Reach of the glow around the window, and the part of the window that stays clear of it. Both are shares of its radius. */
const GLOW = { outside: 1.3, inside: 0.84 }
/** Widest picture of the glow. It is blurred anyway, so it may be scaled up. */
const GLOW_SIZE = 800

/** Sizes of the window, from a point to all of the page. There are many, because the browser goes in straight lines from one to the next. */
const STEPS = 240
const sizesOf = (size: (progress: number) => number) => Array.from({ length: STEPS + 1 }, (_, step) => Math.max(0.004, size(step / STEPS)))
/** Daylight takes its time at both ends. Going back it sets off at once, because the ring comes from outside of the page. */
const SIZES: Record<Theme, number[]> = {
  light: sizesOf((progress) => 1 - (1 - progress ** 2) ** 2.2),
  dark: sizesOf((progress) => 1 - (1 - (1 - progress) ** 1.7) ** 1.3),
}

/** When the lamps began to change. In the future while the rack still waits for its picture. */
let began = -Infinity

/** How far the light of the room is, from 0 right after a change to 1. Read on every frame. */
export const lightsProgress = () => Math.min(1, Math.max(0, (performance.now() - began) / LIGHTS_MS))

interface Rack {
  /** Gets everything ready in the background while the rack keeps running. */
  prepare: (theme: Theme) => Promise<void>
  /** Draws the rack in the theme that was just set. */
  draw: () => Promise<void>
  /** Whether anything of the rack shows on the page. */
  isSeen: () => boolean
  /** The preparations are no longer needed. */
  leave: () => void
}

let rack: Rack | null = null

/** Lets the rack take part. Without it only the page changes. */
export function joinThemeChange(joining: Rack) {
  rack = joining
  return () => {
    rack = null
  }
}

/** Lets the ring run, and returns its animations. The pictures of the page have to be there. */
function startWave(theme: Theme, glowScale: number) {
  const move = (part: string, scaleOf: (size: number) => number) =>
    document.documentElement.animate(
      SIZES[theme].map((size) => ({ transform: `scale(${scaleOf(size)})` })),
      { pseudoElement: `::view-transition-${part}`, duration: WAVE_MS[theme], delay: WAVE_DELAY_MS, fill: 'both' },
    )
  return [
    move('group(day)', (size) => size),
    move('image-pair(day)', (size) => 1 / size),
    move('group(glow)', (size) => size * glowScale),
  ]
}

const glow = document.createElement('div')
glow.className = 'wave-glow'

const wait = (time: number) => new Promise<void>((done) => setTimeout(done, time))

let latest = 0

/** Changes the theme, with the light coming from the middle of an element. */
export async function changeTheme(theme: Theme, source: Element) {
  const { theme: before, setTheme } = useApp.getState()
  if (theme === before) return
  if (prefersReducedMotion() || !('startViewTransition' in document)) {
    setTheme(theme)
    return
  }

  const change = ++latest
  useThemeChange.setState({ next: theme })
  await Promise.race([rack?.prepare(theme), wait(PATIENCE_MS.prepare)])
  if (change !== latest) return
  const { left, top, width, height } = source.getBoundingClientRect()
  const [x, y] = [left + width / 2, top + height / 2]
  const farthest = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y))
  const radius = farthest / GLOW.inside
  const glowSize = Math.min(innerWidth, innerHeight, GLOW_SIZE)
  const root = document.documentElement
  root.style.setProperty('--wave-x', `${x}px`)
  root.style.setProperty('--wave-y', `${y}px`)
  root.style.setProperty('--wave-radius', `${radius}px`)
  root.style.setProperty('--glow-size', `${glowSize}px`)
  root.dataset.wave = theme
  glow.remove()

  const transition = document.startViewTransition(async () => {
    const drawn = rack?.draw()
    const seen = rack?.isSeen() ?? false
    began = seen ? Infinity : -Infinity
    document.body.append(glow)
    flushSync(() => {
      setTheme(theme)
      // Nobody sees the lamps come on, so the rack can rest at once.
      if (!seen) useThemeChange.setState({ next: null })
    })
    await Promise.race([drawn, wait(PATIENCE_MS.draw)])
  })
  const start = () => {
    if (began === Infinity) began = performance.now()
  }
  let wave: Animation[] = []
  // It is refused when the window is hidden. The theme changes all the same.
  await transition.ready.then(() => (wave = startWave(theme, (2 * radius * GLOW.outside) / glowSize))).catch(() => undefined)
  start()
  await transition.finished.catch(() => undefined)
  // They would hold on to the last size for good.
  for (const animation of wave) animation.cancel()
  if (change !== latest) return
  delete root.dataset.wave
  glow.remove()
  rack?.leave()
  await wait(LIGHTS_MS)
  if (change === latest) useThemeChange.setState({ next: null })
}
