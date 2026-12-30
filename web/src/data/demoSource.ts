import { DEMO_UPDATES, demoSeenDevices, sampleDemo, setDemoPower, setDemoProfile, setDemoSaving, setDemoSigns } from './demo'
import {
  addDemoTarget,
  changeDemoTarget,
  demoAlertSettings,
  demoPastAlerts,
  muteDemoAlert,
  removeDemoTarget,
  saveDemoAlertSettings,
  saveDemoHeartbeat,
  unmuteDemoAlert,
} from './demoAlerts'
import { BACKUP_SYSTEM, demoBackupList } from './demoBackups'
import { demoFirewallLog, demoPackets, demoPacketTotals } from './demoFirewall'
import { demoLog, demoStops } from './demoLog'
import { setDemoNasPower, setDemoNasProfile } from './demoNas'
import { demoSystem, hostTasks, journalLines } from './demoSystem'
import { pastTasks, powerTask } from './demoTasks'
import type { DemoTask } from './demoTasks'
import { demoPowerCuts } from './demoUps'
import type { Source, StoredRange } from './source'
import type { Backups, BackupResult, ConnectionInfo, Guest, HistoryPoint, NasInfo, NasKind, NasStatus, PowerAction, Telemetry } from './types'

const INTERVAL = 1000
const LIVE_SAMPLES = 300
const HISTORY_POINTS = 120
/** Age and size of the invented recording. */
const RECORDING = { days: 34, bytes: 41_000_000 }

const RANGE_SECONDS: Record<StoredRange, number> = {
  hour: 3600,
  day: 86_400,
  week: 7 * 86_400,
  month: 30 * 86_400,
  year: 365 * 86_400,
}

const now = () => Date.now() / 1000

const guestIn = ({ hosts }: Telemetry, key: string) => hosts.flatMap(({ guests }) => guests).find((guest) => guest.key === key)
const hostIn = ({ hosts }: Telemetry, id: string) => hosts.find((host) => host.id === id)

function history(range: StoredRange, read: (sample: Telemetry) => Omit<HistoryPoint, 'time'>) {
  const end = now()
  const step = RANGE_SECONDS[range] / HISTORY_POINTS
  return Array.from({ length: HISTORY_POINTS }, (_, index): HistoryPoint => {
    const time = end - (HISTORY_POINTS - 1 - index) * step
    return { time, ...read(sampleDemo(time)) }
  })
}

/** The same values that the server records. */
function recordedValues({ hosts, nasServers, dockers, firewall, ups, websites }: Telemetry, device: string): Partial<Record<string, number>> {
  const known = (values: Record<string, number | null | undefined>) =>
    Object.fromEntries(Object.entries(values).filter((entry): entry is [string, number] => entry[1] != null))
  const nas = device === 'nas' ? nasServers[0] : dockers.find(({ id }) => `docker/${id}` === device)
  if (nas) {
    return known({ cpu: nas.cpu, memory: nas.memoryUsed, temperature: nas.temperature, used: nas.used, received: nas.received, sent: nas.sent })
  }
  if (device === 'firewall') {
    return known({ cpu: firewall?.cpu, download: firewall?.download, upload: firewall?.upload, blocked: firewall?.blockedPerMinute, states: firewall?.states, delay: firewall?.details?.gateways[0]?.delay, temperature: firewall?.details?.temperature })
  }
  if (device === 'ups') return known({ charge: ups?.charge, load: ups?.load, power: ups?.power, voltage: ups?.voltage })
  const website = websites.find(({ id }) => device === `website/${id}`)
  if (website) return { up: website.problem ? 0 : 1 }
  const host = hosts.find(({ id }) => id === device)
  return known({ temperature: host?.cpuTemperatures.length ? Math.max(...host.cpuTemperatures) : null, power: host?.power })
}

function backupResults(guest: Guest) {
  return [...(started.get(guest.key) ?? []), ...pastTasks(guest, now())]
    .filter(({ label, status }) => label === 'Backup' && status !== 'running')
    .map(({ id, startedAt, duration, status, output }): BackupResult => ({
      taskId: id,
      startedAt,
      duration,
      ok: status === 'ok',
      size: output.find((line) => line.includes('file size'))?.split(': ')[2] ?? '',
      error: status === 'ok' ? '' : "storage 'backup' is not online",
    }))
}

function backups(id: string): Backups {
  const tonight = new Date()
  tonight.setHours(26, 0, 0, 0)
  return {
    jobs: [
      { id: 'nightly', comment: 'Every night', schedule: '02:00', storage: 'nas-backup', enabled: true, nextRun: tonight.getTime() / 1000 },
    ],
    guests: (hostIn(sampleDemo(now()), id)?.guests ?? []).map((guest) => {
      const results = backupResults(guest)
      return {
        key: guest.key,
        id: guest.id,
        name: guest.name,
        kind: guest.kind,
        scheduled: true,
        running: guest.saving ?? false,
        last: results[0] ?? null,
        lastSuccess: results.find(({ ok }) => ok) ?? null,
      }
    }),
  }
}

function connections() {
  const list: ConnectionInfo[] = []
  for (const { id, name, version, cluster } of sampleDemo(now()).hosts) {
    const connection = Number(id.split('.')[0])
    const host = { id, name, version, problem: null }
    const known = list.find((entry) => entry.id === connection)
    if (known) known.hosts.push(host)
    else list.push({ id: connection, url: `https://192.0.2.${9 + connection}:8006`, tokenId: 'magirack@pve!monitor', fingerprint: '', cluster, hosts: [host], problem: null })
  }
  return list
}

const COLLECTION = 'https://cdn.jsdelivr.net/gh/selfhst/icons@main'
const ICON_RESULTS = 48

const uploads = new Map<string, string>()
let catalog: Promise<{ Name: string; Reference: string; SVG: string }[]> | undefined

async function searchIcons(query: string) {
  catalog ??= fetch(`${COLLECTION}/index.json`).then((response) => response.json())
  const wanted = query.toLowerCase().replace(/[^a-z0-9]/g, '')
  return (await catalog)
    .filter(({ SVG, Reference }) => SVG === 'Yes' && Reference.replaceAll('-', '').includes(wanted))
    .sort((a, b) => a.Reference.length - b.Reference.length)
    .slice(0, ICON_RESULTS)
    .map(({ Name, Reference }) => ({ id: Reference, name: Name }))
}

/** Tasks started in this demo, newest first. */
const started = new Map<string, DemoTask[]>()
const wait = (seconds: number) => new Promise((resolve) => setTimeout(resolve, seconds * 1000))
const endsRunning = (action: PowerAction) => action === 'start' || action === 'reboot'

async function powerGuest(_host: string, key: string, action: PowerAction) {
  const { label, seconds } = powerTask(action)
  const earlier = started.get(key) ?? []
  const task: DemoTask = { id: `${key}-${now()}`, label, startedAt: now(), duration: null, user: 'demo', status: 'running', output: [`${label} requested`] }
  started.set(key, [task, ...earlier])
  if (action === 'reboot') setDemoPower(key, false)
  await wait(seconds)
  setDemoPower(key, endsRunning(action))
  started.set(key, [{ ...task, duration: seconds, status: 'ok', output: [...task.output, 'TASK OK'] }, ...earlier])
}

async function backupGuest(key: string) {
  const { label, seconds } = powerTask('backup')
  const task: DemoTask = { id: `${key}-${now()}`, label, startedAt: now(), duration: null, user: 'demo', status: 'running', output: ['INFO: creating archive'] }
  const finished: DemoTask = { ...task, duration: seconds, status: 'ok', output: [...task.output, 'INFO: archive file size: 1.38GB', 'TASK OK'] }
  const others = () => (started.get(key) ?? []).filter(({ id }) => id !== task.id)
  started.set(key, [task, ...others()])
  setDemoSaving(key, now() + seconds)
  void wait(seconds).then(() => started.set(key, [finished, ...others()]))
}

const refuse = async () => {
  throw new Error('This is not possible in the demo')
}

function nasConnections(): NasInfo {
  const { nasServers, dockers } = sampleDemo(now())
  const describe = (kind: NasKind) => ({ id, system = '', name, version, problem }: NasStatus) => ({
    id, kind, trueNAS: false, backup: system === BACKUP_SYSTEM, addresses: [`192.0.2.${20 + id}`], user: '', fingerprint: '', system, name, version, problem,
  })
  return { commands: '', servers: [...nasServers.map(describe('nas')), ...dockers.map(describe('docker'))] }
}

export const demoSource: Source = {
  connect: (events) => {
    const start = now()
    events.samples(
      Array.from({ length: LIVE_SAMPLES }, (_, index) => sampleDemo(start - (LIVE_SAMPLES - 1 - index))),
      true,
    )
    const timer = setInterval(() => events.samples([sampleDemo(now())], false), INTERVAL)
    return () => clearInterval(timer)
  },
  hostHistory: async (id, range) =>
    history(range, (sample) => {
      const host = hostIn(sample, id)
      return { cpu: host?.cpu ?? null, memoryUsed: host?.memoryUsed ?? null, received: null, sent: null }
    }),
  guestHistory: async (key, range) =>
    history(range, (sample) => {
      const guest = guestIn(sample, key)
      return {
        cpu: guest?.cpu ?? null,
        memoryUsed: guest?.memoryUsed ?? null,
        received: guest?.received ?? null,
        sent: guest?.sent ?? null,
      }
    }),
  moments: async (from, step, count) => {
    const start = now() - RECORDING.days * 86_400
    return Array.from({ length: count }, (_, index) => {
      const time = Math.min(from + (index + 1) * step - 1, now())
      return time < start || from + index * step > now() ? null : sampleDemo(time)
    })
  },
  recorded: async (device, range) => {
    const end = now()
    const step = RANGE_SECONDS[range] / HISTORY_POINTS
    return Array.from({ length: HISTORY_POINTS }, (_, index) => end - (HISTORY_POINTS - 1 - index) * step)
      .filter((time) => time > end - RECORDING.days * 86_400)
      // Uneven times keep the waves of the demo from looking like a straight line.
      .map((time, index) => ({ ...recordedValues(sampleDemo(time - ((index * 37) % 89)), device), time, recorded: step }))
  },
  historySize: async () => ({ since: now() - RECORDING.days * 86_400, bytes: RECORDING.bytes }),
  pastAlerts: async (from, to) => demoPastAlerts(from, to),
  muteAlert: async (key, hours) => muteDemoAlert(key, hours),
  unmuteAlert: async (key) => unmuteDemoAlert(key),
  alertSettings: async () => demoAlertSettings(),
  saveAlertSettings: async (options, rules) => saveDemoAlertSettings(options, rules),
  addTarget: async (form) => addDemoTarget(form),
  changeTarget: async (id, serious) => changeDemoTarget(id, { serious }),
  removeTarget: async (id) => removeDemoTarget(id),
  testTarget: async (id) => changeDemoTarget(id, { sentAt: now() }),
  saveHeartbeat: async (address) => saveDemoHeartbeat(address),
  guestDetails: async () => ({ startsWithHost: true, snapshots: [{ name: 'before-upgrade', createdAt: now() - 2.6 * 86_400 }] }),
  guestTasks: async (key) => {
    const guest = guestIn(sampleDemo(now()), key)
    return guest ? [...(started.get(key) ?? []), ...pastTasks(guest, now())] : []
  },
  taskLog: async () => [],
  seenDevices: async () => demoSeenDevices(now()),
  hostTasks: async (host, onlyFailed) => hostTasks(host, now()).filter(({ status }) => !onlyFailed || status === 'failed'),
  journal: async (host) => ({ allowed: true, lines: journalLines(host.split('.')[1], now()) }),
  system: async () => demoSystem(now()),
  backups: async (host) => backups(host),
  updates: async (host) => (hostIn(sampleDemo(now()), host)?.updates ? DEMO_UPDATES : []),
  saveProfile: async (key, profile) => setDemoProfile(key, profile),
  saveNasProfile: async (item, profile) => setDemoNasProfile(item, profile),
  imageUpdates: async () => ({ automatic: true, checking: false, images: 13, checkedAt: now() - 3 * 3600, private: [], silent: [] }),
  setImageUpdates: async () => {},
  checkImages: refuse,
  saveSigns: async (signs) => setDemoSigns(signs),
  saveBrand: async () => {},
  searchIcons,
  uploadIcon: async (file) => {
    const url = URL.createObjectURL(file)
    uploads.set(url, url)
    return url
  },
  iconUrl: (id) => uploads.get(id) ?? `${COLLECTION}/svg/${id}.svg`,
  connections: async () => connections(),
  connectServer: refuse,
  disconnectServer: refuse,
  nas: async () => nasConnections(),
  nasLog: async (_server, query) => demoLog(query, now()),
  appLog: async () => [],
  nasStops: async () => demoStops(now()),
  connectNas: refuse,
  connectTrueNas: refuse,
  connectBackupServer: refuse,
  nasBackups: async () => demoBackupList(now()),
  disconnectNas: refuse,
  snmp: refuse,
  connectSnmp: refuse,
  disconnectSnmp: refuse,
  reportSetup: refuse,
  ups: refuse,
  connectUps: refuse,
  disconnectUps: refuse,
  websites: async () => sampleDemo(now()).websites.map(({ id, name, address, icon }) => ({ id, name, url: address, icon })),
  addWebsite: refuse,
  changeWebsite: refuse,
  removeWebsite: refuse,
  powerCuts: async () => demoPowerCuts(now()),
  packets: async (query) => demoPackets(query, now()),
  packetTotals: async () => demoPacketTotals(now()),
  firewallLog: async (query, topic) => demoFirewallLog(query, topic, now()),
  powerGuest,
  backupGuest,
  powerNasItem: async (item, action) => {
    await wait(powerTask(action).seconds)
    setDemoNasPower(item, endsRunning(action))
  },
  openConsole: () => {
    throw new Error('The demo has no consoles.')
  },
  control: refuse,
  enableControl: refuse,
  disableControl: refuse,
}
