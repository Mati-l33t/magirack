import { EMPTY_HOST } from '../../data/empty'
import type { Attention, DeviceId, DockerId, Guest, NeighbourId, ServerId, SwitchPort, Telemetry } from '../../data/types'
import { useApp } from '../../state/app'
import { findHost, problemOf, useServers } from '../../state/hosts'
import { findDocker, systemOf, useDockers } from '../../state/nas'
import { deviceOfPage, isDocker, isServer, serverOf } from '../../state/route'
import { signOf } from '../../state/signs'
import { useTelemetry } from '../../state/telemetry'
import { useAttention } from '../../state/useAttention'
import { bytes, count, degrees, duration, megabits, percent, span, volts, watts } from '../format'
import { deviceOf } from '../ports'

export type Fact = [label: string, value: string | null]

export interface BoardDevice {
  id: DeviceId
  /** Name on its sign in the rack. */
  name: string
  level: 'ok' | 'warning' | 'failed' | 'unknown'
  /** It does not answer, so its values are old. */
  silent: boolean
  /** The state in one or two words. */
  state: string
  /** What the device is there for, for example how many guests are running. */
  summary: string
  /** How busy it is. */
  load: string
  facts: Fact[]
  /** Traffic in both directions, or null when nothing measures it. */
  traffic: number | null
  problems: Attention[]
}

const sum = (...values: (number | null | undefined)[]) =>
  values.every((value) => value == null) ? null : values.reduce<number>((total, value) => total + (value ?? 0), 0)

const highest = <T,>(items: T[], read: (item: T) => number | null) =>
  items.reduce<T | null>((best, item) => ((read(item) ?? -1) > (best === null ? -1 : (read(best) ?? -1)) ? item : best), null)

const list = (...parts: (string | null | false | undefined)[]) => parts.filter(Boolean).join(', ')

export const portTraffic = ({ received, sent }: SwitchPort) => sum(received, sent)

export function busiestPort(ports: SwitchPort[]) {
  const port = highest(ports, portTraffic)
  const traffic = port && portTraffic(port)
  return port && traffic ? list(count(port.number), deviceOf(port), megabits(traffic)) : null
}

type Reading = Pick<BoardDevice, 'summary' | 'load' | 'facts' | 'traffic'>

function readServer(telemetry: Telemetry, id: ServerId): Reading {
  const host = findHost(telemetry, serverOf(id)) ?? EMPTY_HOST
  const running = host.guests.filter((guest) => guest.running)
  const hottest = host.cpuTemperatures.length > 0 ? degrees(Math.max(...host.cpuTemperatures)) : null
  const busiest = highest<Guest>(running, ({ cpu }) => cpu)
  const port = telemetry.switch?.ports.find(({ rack }) => rack === id)
  // Proxmox does not tell the traffic of the host itself, so without a switch its guests are counted.
  const guests = sum(...running.flatMap(({ received, sent }) => [received, sent]))
  return {
    summary: list(signOf(telemetry, id) !== host.name && host.name, `${running.length} of ${host.guests.length} running`),
    load: list(`${percent(host.cpu)} processor`, hottest),
    facts: [
      ['Processor', percent(host.cpu)],
      ['Memory', percent(host.memoryUsed / (host.memoryTotal || 1))],
      ['Hottest CPU', hottest],
      ['Power', host.power === null ? null : `${count(host.power)} W`],
      ['Busiest', busiest && `${busiest.name}, ${percent(busiest.cpu)}`],
      ['Uptime', duration(host.uptime)],
    ],
    traffic: port ? portTraffic(port) : guests,
  }
}

function readNas({ nas }: Telemetry): Reading {
  if (!nas) return { summary: '', load: '', facts: [], traffic: null }
  const hottest = highest(nas.disks, ({ temperature }) => temperature)?.temperature ?? null
  const running = nas.containers.filter((container) => container.running).length
  const space = nas.capacity > 0 && `${bytes(nas.used)} of ${bytes(nas.capacity)} used`
  return {
    summary: list(space) || nas.name,
    load: list(space) || nas.name,
    facts: [
      ['Processor', nas.cpu === null ? null : percent(nas.cpu)],
      ['Memory', nas.memoryTotal > 0 ? percent(nas.memoryUsed / nas.memoryTotal) : null],
      ['Disks', nas.disks.length > 0 ? count(nas.disks.length) : null],
      ['Hottest disk', hottest === null ? null : degrees(hottest)],
      ['Containers', nas.containers.length > 0 ? `${running} of ${nas.containers.length} running` : null],
      ['Uptime', duration(nas.uptime)],
    ],
    traffic: sum(nas.received, nas.sent),
  }
}

function readDocker(telemetry: Telemetry, id: DockerId): Reading {
  const docker = findDocker(telemetry, id)
  if (!docker) return { summary: '', load: '', facts: [], traffic: null }
  const { name, cpu, memoryUsed, memoryTotal, used, capacity, containers, uptime } = docker
  const running = `${containers.filter((container) => container.running).length} of ${containers.length} running`
  return {
    summary: list(signOf(telemetry, id) !== name && name, running),
    load: list(cpu !== null && `${percent(cpu)} processor`, memoryTotal > 0 && `${percent(memoryUsed / memoryTotal)} memory`),
    facts: [
      ['Containers', running],
      ['Processor', cpu === null ? null : percent(cpu)],
      ['Memory', memoryTotal > 0 ? percent(memoryUsed / memoryTotal) : null],
      ['Storage', capacity > 0 ? `${bytes(used)} of ${bytes(capacity)} used` : null],
      ['System', systemOf(docker)],
      ['Uptime', duration(uptime)],
    ],
    traffic: sum(docker.received, docker.sent),
  }
}

function readFirewall({ firewall }: Telemetry): Reading {
  if (!firewall) return { summary: '', load: '', facts: [], traffic: null }
  const { download, upload, blockedPerMinute, networks, states, uptime, name } = firewall
  const devices = networks.reduce((total, network) => total + (network.internet ? 0 : network.devices), 0)
  const blocked = blockedPerMinute === null ? null : count(Math.round(blockedPerMinute))
  return {
    summary: devices > 0 ? `${count(devices)} devices in the network` : name,
    load: blocked === null ? name : `${blocked} blocked per minute`,
    facts: [
      ['Download', download === null ? null : megabits(download)],
      ['Upload', upload === null ? null : megabits(upload)],
      ['Blocked per minute', blocked],
      ['Devices', devices > 0 ? count(devices) : null],
      ['Open connections', count(states)],
      ['Uptime', duration(uptime)],
    ],
    traffic: sum(download, upload),
  }
}

function readSwitch({ switch: network }: Telemetry): Reading {
  if (!network) return { summary: '', load: '', facts: [], traffic: null }
  const { ports, powerUsed, uptime } = network
  const linked = `${ports.filter(({ speed }) => speed !== null).length} of ${ports.length} ports in use`
  return {
    summary: linked,
    load: linked,
    facts: [
      ['Busiest port', busiestPort(ports)],
      ['PoE power', powerUsed === null ? null : `${count(powerUsed)} W`],
      ['Uptime', duration(uptime)],
    ],
    traffic: sum(...ports.filter(({ rack }) => rack === 'firewall').map(portTraffic)),
  }
}

function readUps({ ups }: Telemetry): Reading {
  if (!ups) return { summary: '', load: '', facts: [], traffic: null }
  const { status, charge, load, power, voltage, runtime, model } = ups
  return {
    summary: status || model,
    load: list(charge !== null && `${percent(charge)} charged`, power !== null && watts(power)) || status,
    facts: [
      ['Battery', charge === null ? null : percent(charge)],
      ['Load', load === null ? null : percent(load)],
      ['Power', power === null ? null : watts(power)],
      ['Mains', voltage === null ? null : volts(voltage)],
      ['Time left', runtime === null ? null : span(runtime)],
      ['Model', model],
    ],
    traffic: null,
  }
}

const READERS: Record<NeighbourId, (telemetry: Telemetry) => Reading> = {
  nas: readNas,
  firewall: readFirewall,
  switch: readSwitch,
  ups: readUps,
}

/** What the overview tells about each connected device. */
export function useBoardDevices(): BoardDevice[] {
  const { current, problem } = useTelemetry()
  const integrations = useApp((state) => state.integrations)
  const attention = useAttention()
  const servers = useServers()
  const dockers = useDockers()

  const neighbours = (['nas', 'firewall', 'switch', 'ups'] as const).filter((id) => integrations[id] && current[id])
  const ids: DeviceId[] = [...(current.hosts.length > 0 ? servers : []), ...dockers, ...neighbours]
  return ids.map((id) => {
    const problems = attention.filter(({ page }) => deviceOfPage(page) === id)
    const silent = problemOf({ current, problem }, id) !== null
    const known = isServer(id) || Boolean((isDocker(id) ? findDocker(current, id) : current[id])?.name)
    const [level, state]: [BoardDevice['level'], string] = silent
      ? ['failed', 'No answer']
      : !known
        ? ['unknown', 'Connecting']
        : problems.length > 0
          ? [problems[0].level, problems.length === 1 ? '1 problem' : `${problems.length} problems`]
          : ['ok', 'Fine']
    const reading = isServer(id) ? readServer(current, id) : isDocker(id) ? readDocker(current, id) : READERS[id](current)
    return { id, name: signOf(current, id), level, state, silent, problems, ...reading }
  })
}
