import type { PowerCut, UpsStatus } from './types'
import { wave } from './wave'

const HOUR = 3600
const DAY = 24 * HOUR
/** What the UPS can carry, in watts. */
const MOST_POWER = 900
const FULL_RUNTIME = 41 * 60

const opened = Date.now() / 1000

export function demoUps(time: number): UpsStatus {
  const load = 0.31 + wave(time, 260, 140) * 0.05 + wave(time, 261, 17) * 0.015
  return {
    name: 'rack',
    model: 'Line-interactive UPS 1500',
    via: 'NUT',
    health: 'ok',
    status: 'On mains power',
    onBattery: false,
    since: null,
    charge: 1,
    load,
    runtime: (FULL_RUNTIME * 0.33) / load,
    power: load * MOST_POWER,
    voltage: Math.round((228 + wave(time, 262, 900) * 7 + wave(time, 263, 40) * 1.5) * 10) / 10,
    temperature: null,
    problem: null,
  }
}

const CUTS = [
  { age: 9.3 * DAY, seconds: 14, off: false },
  { age: 38.6 * DAY, seconds: 2 * 60 + 51, off: false },
  { age: 121.2 * DAY, seconds: 1.7 * HOUR, off: true },
  { age: 121.9 * DAY, seconds: 3, off: false },
]

export const demoPowerCuts = (now: number): PowerCut[] =>
  CUTS.map(({ age, seconds, off }) => ({ startedAt: Math.round(opened - age), endedAt: Math.min(now, Math.round(opened - age + seconds)), off }))
