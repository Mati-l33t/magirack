import { create } from 'zustand'
import { EMPTY } from '../data/empty'
import { isDemo, source } from '../data/source'
import type { Problem, Telemetry } from '../data/types'
import { useApp } from './app'
import { dockerDevice, nasDevice, serverDevice } from './route'
import { useSession } from './session'

/** Seconds of live data that charts show. */
export const LIVE_WINDOW = 300

/** The state of the rack at one time, with what led to it. */
interface View {
  current: Telemetry
  history: Telemetry[]
  /** Seconds that the history covers. */
  window: number
}

interface TelemetryState extends View {
  /** False until the first data arrives. */
  ready: boolean
  problem: Problem | null
  /** The values are from the timeline instead of the live data. */
  past: boolean
}

const INITIAL: TelemetryState = { ready: false, current: EMPTY, history: [], window: LIVE_WINDOW, problem: null, past: false }

/** What the app shows: the live data, or a time from the past. */
export const useTelemetry = create<TelemetryState>(() => INITIAL)

/** The latest data. It goes on while the app shows the past. */
let live = INITIAL
let shown: View | null = null

function update(change: Partial<TelemetryState>) {
  live = { ...live, ...change }
  if (!shown) useTelemetry.setState(live)
}

/** Nothing can be started or stopped in the past. */
const withoutControl = (sample: Telemetry): Telemetry => ({
  ...sample,
  hosts: sample.hosts.map((host) => ({ ...host, control: { guests: false, consoles: false, backups: '' } })),
  nasServers: sample.nasServers.map((nas) => ({ ...nas, control: false })),
  dockers: sample.dockers.map((docker) => ({ ...docker, control: false })),
})

export function showPast(view: View) {
  shown = { ...view, current: withoutControl(view.current) }
  useTelemetry.setState({ ...shown, ready: true, problem: null, past: true })
}

export function goLive() {
  if (!shown) return
  shown = null
  useTelemetry.setState(live)
}

/** Puts servers in the rack as soon as they are connected. */
function showServers(telemetry: Telemetry) {
  const { servers, nasServers, dockers, racks, setMachines } = useApp.getState()
  const machines = {
    servers: telemetry.hosts.map(({ id }) => serverDevice(id)),
    nasServers: telemetry.nasServers.map(({ id }) => nasDevice(id)),
    dockers: telemetry.dockers.map(({ id }) => dockerDevice(id)),
    racks: telemetry.racks ?? {},
  }
  if (JSON.stringify(machines) !== JSON.stringify({ servers, nasServers, dockers, racks })) setMachines(machines)
}

/** Puts the other devices in the rack as soon as they are connected. */
function showDevices(telemetry: Telemetry) {
  const { integrations, setIntegration } = useApp.getState()
  // Right after a start of MagiRack nobody knows yet whether the firewall has a UPS.
  const waits = telemetry.ups === null && telemetry.firewall?.details?.waiting
  for (const id of ['firewall', 'switch', ...(waits ? [] : (['ups'] as const))] as const) {
    const connected = telemetry[id] !== null
    if (integrations[id] !== connected) setIntegration(id, connected)
  }
}

/** Follows the live data and returns a function that stops and forgets it. */
export function startFeed() {
  const stop = source.connect({
    samples: (samples, replace) => {
      const current = samples[samples.length - 1]
      const all = replace ? samples : [...live.history, ...samples]
      update({ ready: true, current, history: all.filter(({ time }) => current.time - time <= LIVE_WINDOW) })
      showServers(current)
      if (!isDemo) showDevices(current)
    },
    problem: (problem) => {
      if (problem?.setup) {
        showServers(EMPTY)
        if (!isDemo) showDevices(EMPTY)
        update({ ...INITIAL, problem })
        return
      }
      if (problem?.title !== live.problem?.title) update({ problem })
    },
    signedOut: () => useSession.getState().lock(),
  })
  return () => {
    stop()
    shown = null
    update(INITIAL)
  }
}
