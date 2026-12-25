import { create } from 'zustand'
import { source } from '../data/source'
import type { Guest, NasItem, PowerAction, Telemetry } from '../data/types'
import { findGuest } from './hosts'
import { findNas, nasOfNumber } from './nas'
import { useTelemetry } from './telemetry'

/** The live data follows a finished action after a moment. */
const USUAL_WAIT = 15
/** A virtual machine takes its time to shut down, or ignores the request. */
const SHUTDOWN_WAIT = 180

interface ControlState {
  /** Action in progress per target. */
  pending: Record<string, PowerAction | undefined>
  /** Why the last action of a target failed. */
  errors: Record<string, string | undefined>
  run: (key: string, action: PowerAction, perform: () => Promise<void>) => Promise<void>
  forget: (key: string) => void
}

/** Runs of an action, so that only the newest one of a target reports its end. */
let runs = 0
const newest = new Map<string, number>()

export const useControl = create<ControlState>((set) => ({
  pending: {},
  errors: {},
  run: async (key, action, perform) => {
    const run = ++runs
    newest.set(key, run)
    set(({ pending, errors }) => ({ pending: { ...pending, [key]: action }, errors: { ...errors, [key]: undefined } }))
    const error = await perform().then(
      () => undefined,
      ({ message }: Error) => message,
    )
    if (newest.get(key) !== run) return
    set(({ pending, errors }) => ({ pending: { ...pending, [key]: undefined }, errors: { ...errors, [key]: error } }))
  },
  forget: (key) => set(({ errors }) => ({ errors: { ...errors, [key]: undefined } })),
}))

/** Waits until the live data shows something, and returns whether it did in time. */
function shows(check: (telemetry: Telemetry) => boolean, seconds: number) {
  return new Promise<boolean>((resolve) => {
    const finish = (seen: boolean) => {
      clearTimeout(timer)
      unsubscribe()
      resolve(seen)
    }
    const timer = setTimeout(() => finish(false), seconds * 1000)
    const unsubscribe = useTelemetry.subscribe(({ current }) => check(current) && finish(true))
  })
}

const endsRunning = (action: PowerAction) => action === 'start' || action === 'reboot'

export const guestTarget = (key: string) => `guest ${key}`
export const nasItemKey = ({ server, kind, name }: NasItem) => `${server} ${kind} ${name}`

export function findNasItem(telemetry: Telemetry, { server, kind, name }: NasItem) {
  const nas = findNas(telemetry, nasOfNumber(server))
  if (kind === 'container') return nas?.containers.find((container) => container.name === name)
  return nas?.machines.find((machine) => machine.name === name && machine.kind === kind)
}

export function powerGuest({ key }: Guest, action: PowerAction) {
  const host = useTelemetry.getState().current.hosts.find(({ guests }) => guests.some((guest) => guest.key === key))
  return useControl.getState().run(guestTarget(key), action, async () => {
    await source.powerGuest(host?.id ?? '', key, action)
    await shows((telemetry) => findGuest(telemetry, key)?.running === endsRunning(action), USUAL_WAIT)
  })
}

export function powerNasItem(item: NasItem, action: PowerAction) {
  return useControl.getState().run(nasItemKey(item), action, async () => {
    await source.powerNasItem(item, action)
    const patient = item.kind !== 'container' && action === 'shutdown'
    const seen = await shows((telemetry) => findNasItem(telemetry, item)?.running === endsRunning(action), patient ? SHUTDOWN_WAIT : USUAL_WAIT)
    if (patient && !seen) throw new Error('It is still running. Some systems ignore the request to shut down. Force stop ends it at once.')
  })
}
