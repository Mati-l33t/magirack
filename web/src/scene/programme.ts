/**
 * What the screen of the rack console shows while the rack runs: a few pictures that take turns. They tell what
 * nothing else in the window does, so the picture about a device is left out while its page is open.
 */

import type { Backups, DeviceId, Disk, HostTask, NeighbourId, Telemetry } from '../data/types'
import { summarize, titleOf } from '../state/hosts'
import { isNas, isServer } from '../state/route'
import { ago, bytes, clock, count, degrees, megabits, percent, span, volts, watts } from '../ui/format'
import { heatRatio } from '../ui/heat'
import type { Course, Fact, Line, Picture, Row, Tone } from './screenPicture'

/** Rows of the version for a close view. The one from far away shows the first few. */
const ROWS = 8
const LOG_LINES = 12
const FULL = { warning: 0.85, failed: 0.95 }
const DAY = 86_400
/** Tasks of the same kind with less time between them belong together. */
const SAME_RUN = 3600

export interface Material {
  current: Telemetry
  history: Telemetry[]
  /** Seconds that the history covers. */
  window: number
  attention: Telemetry['attention']
  tasks: HostTask[]
  backups: Backups['guests']
}

export interface Turn {
  id: string
  /** Device whose page tells the same. */
  about: 'server' | 'nas' | NeighbourId | null
  picture: Picture
}

type Read = (sample: Telemetry) => number | null

function courseOf({ current, history, window }: Material, label: string, read: Read): Course {
  const points = history.flatMap((sample) => {
    const value = read(sample)
    return value === null ? [] : [{ at: 1 - (current.time - sample.time) / window, value }]
  })
  return { label, points }
}

/** The values of the panel, for when it is not there. */
function summary(material: Material): Picture {
  const { hosts } = material.current
  const { cpu, memoryUsed, memoryTotal, hottest, power, running, guests } = summarize(hosts)
  const memory = memoryUsed / (memoryTotal || 1)
  const facts: Fact[] = [
    { label: 'Processor', value: percent(cpu), share: cpu },
    { label: 'Memory', value: percent(memory), share: memory },
  ]
  if (hottest !== null) facts.push({ label: 'Hottest CPU', value: degrees(hottest), share: heatRatio(hottest) })
  if (power !== null) facts.push({ label: 'Power', value: `${Math.round(power)} W`, share: null })
  facts.push({ label: 'Running', value: `${running} of ${guests}`, share: running / (guests || 1) })
  return {
    kind: 'values',
    facts,
    course: courseOf(material, 'Processor', (sample) => summarize(sample.hosts).cpu),
    lines: material.attention.map(({ title, level }) => ({ time: '', text: title, tone: level })),
  }
}

function busiest({ current: { hosts } }: Material): Picture | null {
  const running = hosts.filter(({ problem }) => !problem).flatMap(({ guests }) => guests.filter((guest) => guest.running))
  if (running.length === 0) return null
  const rows = running
    .sort((a, b) => b.cpu - a.cpu)
    .slice(0, ROWS)
    .map(({ name, cpu, memoryUsed, received, sent }): Row => {
      const traffic = received === null || sent === null ? '' : `, ${megabits(received + sent)}`
      return { name, detail: `${bytes(memoryUsed)} memory${traffic}`, value: percent(cpu), share: cpu, tone: 'text' }
    })
  return { kind: 'rows', title: 'Busiest now', rows }
}

function lastBackups({ backups }: Material): Picture | null {
  const known = backups.flatMap(({ name, last }) => (last ? [{ name, last }] : []))
  if (known.length === 0) return null
  const sorted = known.sort((a, b) => Number(a.last.ok) - Number(b.last.ok) || b.last.startedAt - a.last.startedAt)
  const failed = sorted.filter(({ last }) => !last.ok)
  const newest = Math.max(...known.map(({ last }) => last.startedAt))
  return {
    kind: 'tally',
    title: 'Last backups',
    value: `${known.length - failed.length} of ${known.length}`,
    note: failed.length > 0 ? `Failed: ${failed.map(({ name }) => name).join(', ')}` : `All fine, ${ago(newest)}`,
    tone: failed.length > 0 ? 'failed' : 'ok',
    marks: known.map(({ last }): Tone => (last.ok ? 'ok' : 'failed')).reverse(),
    rows: sorted.map(({ name, last }) => ({
      name,
      detail: last.ok ? last.size : 'failed',
      value: ago(last.startedAt),
      share: null,
      tone: last.ok ? 'text' : 'failed',
    })),
  }
}

function network(material: Material): Picture | null {
  const { firewall } = material.current
  if (!firewall || firewall.problem || firewall.blockedPerMinute === null) return null
  const course = courseOf(material, 'Blocked per minute', (sample) => sample.firewall?.blockedPerMinute ?? null)
  const peak = Math.max(1, ...course.points.map(({ value }) => value)) * 1.2
  const inside = firewall.networks.filter(({ internet }) => !internet)
  const facts: Fact[] = [{ label: 'Blocked per minute', value: count(Math.round(firewall.blockedPerMinute)), share: null }]
  const devices = inside.reduce((total, { devices: seen }) => total + seen, 0)
  if (devices > 0) facts.push({ label: 'Devices', value: count(devices), share: null })
  facts.push({ label: 'Connections', value: count(firewall.states), share: null })
  if (firewall.upload !== null) facts.push({ label: 'Upload', value: megabits(firewall.upload), share: null })
  return {
    kind: 'values',
    facts,
    course: { ...course, points: course.points.map(({ at, value }) => ({ at, value: value / peak })) },
    lines: inside
      .sort((a, b) => (b.received ?? 0) + (b.sent ?? 0) - (a.received ?? 0) - (a.sent ?? 0))
      .map(({ name, received, sent, devices: seen }) => ({
        time: '',
        text: `${name}: ${received === null || sent === null ? '' : `${megabits(received + sent)}, `}${seen} devices`,
        tone: 'text',
      })),
  }
}

/** The fullest places first. A place that several servers share is counted once. */
function storage({ current: { hosts, nasServers, dockers } }: Material): Picture | null {
  const single = nasServers.length === 1
  const places = [
    ...[...nasServers, ...dockers]
      .filter(({ problem }) => !problem)
      .flatMap((server) => server.fileSystems.map((system) => (single && server === nasServers[0] ? system : { ...system, name: `${server.name} ${system.name}` }))),
    ...hosts.flatMap(({ storages }) => storages.filter(({ online }) => online)),
  ].filter(({ capacity }) => capacity > 0)
  const different = places.filter(({ name, capacity }, index) => places.findIndex((other) => other.name === name && other.capacity === capacity) === index)
  if (different.length === 0) return null
  const rows = different
    .map(({ name, used, capacity }) => ({ name, share: used / capacity, detail: `${bytes(capacity - used)} free of ${bytes(capacity)}` }))
    .sort((a, b) => b.share - a.share)
    .slice(0, ROWS)
    .map((row): Row => ({ ...row, value: percent(row.share), tone: row.share >= FULL.failed ? 'failed' : row.share >= FULL.warning ? 'warning' : 'text' }))
  return { kind: 'rows', title: 'Fullest storage', rows }
}

const OUTCOMES: Record<HostTask['status'], { text: string; tone: Tone }> = {
  running: { text: 'running', tone: 'text' },
  ok: { text: 'done', tone: 'ok' },
  warning: { text: 'warnings', tone: 'warning' },
  failed: { text: 'failed', tone: 'failed' },
}

const day = (seconds: number) => new Date(seconds * 1000).toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })

/** A night of backups takes one line. */
function log({ current: { time }, tasks }: Material): Picture | null {
  const groups: HostTask[][] = []
  for (const task of tasks) {
    const last = groups.at(-1)?.at(-1)
    if (last?.label === task.label && last.status === task.status && last.startedAt - task.startedAt < SAME_RUN) groups.at(-1)?.push(task)
    else groups.push([task])
  }
  if (groups.length === 0) return null
  const lines = groups.slice(0, LOG_LINES).map((group): Line => {
    const [{ label, subject, startedAt, status }] = group
    return {
      time: time - startedAt < DAY ? clock(startedAt) : day(startedAt),
      text: group.length > 1 ? `${label} (${group.length})` : subject ? `${label} ${subject}` : label,
      outcome: OUTCOMES[status].text,
      tone: OUTCOMES[status].tone,
    }
  })
  return { kind: 'log', title: 'Latest tasks', lines }
}

/** What the UPS carries, and how long its battery would last. */
function battery(material: Material): Picture | null {
  const { ups } = material.current
  if (!ups || ups.problem || !ups.status) return null
  const facts: Fact[] = []
  if (ups.charge !== null) facts.push({ label: 'UPS battery', value: percent(ups.charge), share: ups.charge })
  if (ups.load !== null) facts.push({ label: 'UPS load', value: percent(ups.load), share: ups.load })
  if (ups.power !== null) facts.push({ label: 'Devices take', value: watts(ups.power), share: null })
  if (ups.voltage !== null) facts.push({ label: 'Mains', value: ups.onBattery ? 'out' : volts(ups.voltage), share: null })
  if (ups.runtime !== null) facts.push({ label: 'Would last', value: span(ups.runtime), share: null })
  if (facts.length === 0) return null
  const course = courseOf(material, 'Load of the UPS', (sample) => (sample.ups?.problem ? null : (sample.ups?.load ?? null)))
  const peak = Math.max(0.01, ...course.points.map(({ value }) => value)) * 1.3
  return {
    kind: 'values',
    facts,
    course: { ...course, points: course.points.map(({ at, value }) => ({ at, value: value / peak })) },
    lines: [{ time: '', text: ups.status, tone: ups.health === 'unknown' ? 'text' : ups.health }],
  }
}

/** The warmest parts of the rack, for the heat view. */
export function warmest({ hosts, nasServers, dockers, limits }: Telemetry): Picture | null {
  const several = hosts.length > 1
  const disks = (list: Disk[], place: string) =>
    list.flatMap(({ id, model, temperature }) => (temperature === null ? [] : [{ name: `Disk ${id.replace(/^Bay /, '')}`, detail: `${place}, ${model}`, temperature }]))
  const parts = [
    ...hosts.flatMap((host) =>
      host.cpuTemperatures.map((temperature, index) => ({
        name: host.cpuTemperatures.length > 1 ? `CPU ${index + 1}` : 'CPU',
        detail: several ? titleOf(host) : host.processor,
        temperature,
      })),
    ),
    ...hosts.flatMap((host) => disks(host.disks, titleOf(host))),
    ...[...nasServers, ...dockers].flatMap((server) => disks(server.disks, server.name)),
  ]
  if (parts.length === 0) return null
  const rows = parts
    .sort((a, b) => b.temperature - a.temperature)
    .slice(0, ROWS)
    .map(({ name, detail, temperature }): Row => ({
      name,
      detail,
      value: degrees(temperature),
      share: heatRatio(temperature),
      tone: temperature >= limits.processor ? 'failed' : 'text',
    }))
  return { kind: 'rows', title: 'Warmest parts', rows }
}

const TURNS: { id: string; about: Turn['about']; draw: (material: Material) => Picture | null }[] = [
  { id: 'busiest', about: 'server', draw: busiest },
  { id: 'backups', about: 'server', draw: lastBackups },
  { id: 'storage', about: 'nas', draw: storage },
  { id: 'network', about: 'firewall', draw: network },
  { id: 'battery', about: 'ups', draw: battery },
  { id: 'log', about: null, draw: log },
]

interface Around {
  /** Device whose page is open. */
  opened: DeviceId | null
  /** The panel with the most important values is in the window. */
  hasPanel: boolean
}

/** All pictures that have something to tell, in the order of their turns. */
export function programme(material: Material, { opened, hasPanel }: Around): Turn[] {
  const page = opened && (isServer(opened) ? 'server' : isNas(opened) ? 'nas' : opened)
  const { hosts, nasServers, dockers, firewall, switch: network, ups } = material.current
  const turns = [...(hasPanel || hosts.length === 0 ? [] : [{ id: 'summary', about: 'server' as const, draw: summary }]), ...TURNS].flatMap(({ id, about, draw }) => {
    const picture = about !== null && about === page ? null : draw(material)
    return picture ? [{ id, about, picture }] : []
  })
  if (turns.length > 0) return turns
  if (hosts.length > 0) return [{ id: 'summary', about: 'server', picture: summary(material) }]
  const devices = [...nasServers, ...dockers, firewall, network, ups].filter((device) => device !== null).length
  const picture: Picture = { kind: 'tally', title: 'Connected', value: count(devices), note: 'No Proxmox server yet', tone: 'text', marks: [], rows: [] }
  return [{ id: 'summary', about: null, picture }]
}
