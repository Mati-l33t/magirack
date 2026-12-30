import { ask, get, openSocket, readSession, send, upload } from './api'
import { EMPTY } from './empty'
import { numberOf } from '../state/route'
import type { FeedEvents, Permission, Source } from './source'
import type { BoxId, GuestTask, LogQuery, NasStatus, PowerAction, Problem, Telemetry } from './types'

const FIRST_RETRY = 1000
const LONGEST_RETRY = 15_000
/** Samples come every two seconds. Without any for this long, nobody is there. */
const LONGEST_SILENCE = 30_000

/** Recordings from before there could be several NAS have a single one. */
type Sample = Partial<Telemetry> & { nas?: NasStatus | null; signs?: { nas?: string } }

function complete({ nas, ...sample }: Sample): Telemetry {
  const nasServers = nas ? [{ ...nas, id: 0, sign: sample.signs?.nas ?? '', control: false }] : []
  return { ...EMPTY, nasServers, ...sample }
}

interface Message {
  type: 'history' | 'sample' | 'problem'
  samples?: Sample[]
  problem: Problem | null
}

const gone = (): Problem => ({ title: 'MagiRack does not respond', since: Date.now() / 1000 })

function connect(events: FeedEvents) {
  let socket: WebSocket | null = null
  let timer = 0
  let silence = 0
  let retry = FIRST_RETRY
  let stopped = false

  // A server that froze or lost its power never closes the connection.
  const expectAnswer = (expected: boolean) => {
    clearTimeout(silence)
    if (expected) silence = window.setTimeout(giveUp, LONGEST_SILENCE)
  }

  const giveUp = () => {
    if (socket) {
      socket.onopen = socket.onmessage = socket.onclose = null
      socket.close()
    }
    events.problem(gone())
    void reconnect()
  }

  const open = () => {
    socket = openSocket('live')
    expectAnswer(true)
    socket.onmessage = ({ data }: MessageEvent<string>) => {
      const { type, samples = [], problem } = JSON.parse(data) as Message
      retry = FIRST_RETRY
      if (samples.length > 0) {
        events.samples(samples.map(complete), type === 'history')
      }
      events.problem(problem)
      // While there is a problem, nothing else may come.
      expectAnswer(samples.length > 0 && !problem)
    }
    socket.onclose = reconnect
  }

  // A failed connection does not say why, so the session is checked first.
  const reconnect = async () => {
    expectAnswer(false)
    if (stopped) return
    try {
      const { signedIn } = await readSession()
      if (stopped) return
      if (!signedIn) return events.signedOut()
    } catch {
      if (stopped) return
      events.problem(gone())
    }
    timer = window.setTimeout(open, retry)
    retry = Math.min(retry * 2, LONGEST_RETRY)
  }

  open()
  return () => {
    stopped = true
    clearTimeout(timer)
    expectAnswer(false)
    socket?.close()
  }
}

const TASK_CHECK = 1500
const wait = (milliseconds: number) => new Promise((resolve) => setTimeout(resolve, milliseconds))

const reasonOf = (lines: string[]) => lines.findLast((line) => line.startsWith('TASK ERROR'))?.replace(/^TASK ERROR: */, '')

/** Starts a task in Proxmox and follows it to its end. */
async function powerGuest(host: string, guest: string, action: PowerAction) {
  const { task: taskId } = await ask<{ task: string }>('POST', `guests/${guest}/power`, { action })
  for (;;) {
    await wait(TASK_CHECK)
    // The list can be out of reach for a moment, for example when this very guest is the network.
    const tasks = await get<GuestTask[]>(`guests/${guest}/tasks`).catch(() => [])
    const task = tasks.find((entry) => entry.id === taskId)
    if (task?.status === 'failed') {
      const lines = await get<string[]>(`hosts/${host}/tasks/${encodeURIComponent(taskId)}/log`).catch(() => [])
      throw new Error(`Proxmox could not do it: ${reasonOf(lines) ?? 'see the logs for the reason'}`)
    }
    if (task && task.status !== 'running') return
  }
}

const PERMISSION_PATHS: Record<Permission['of'], [device: string, part: string]> = {
  guests: ['proxmox', 'control'],
  consoles: ['proxmox', 'consoles'],
  backups: ['proxmox', 'backups'],
  nas: ['nas', 'control'],
  truenas: ['nas', 'control'],
  docker: ['nas', 'control'],
}

function controlPath({ of, connection }: Permission) {
  const [device, part] = PERMISSION_PATHS[of]
  return `${device}/${connection}/${part}`
}

const nasPath = (server: BoxId) => `nas/${numberOf(server)}`

const logPart = ({ before, level, search, limit }: LogQuery) =>
  `level=${level}&limit=${limit}&search=${encodeURIComponent(search)}${before ? `&before=${Math.round(before)}` : ''}`

export const liveSource: Source = {
  connect,
  hostHistory: (host, range) => get(`hosts/${host}/history?range=${range}`),
  guestHistory: (guest, range) => get(`guests/${guest}/history?range=${range}`),
  moments: async (from, step, count) => {
    const found = await get<(Sample | null)[]>(`history/moments?from=${from}&step=${step}&count=${count}`)
    return found.map((sample) => sample && complete(sample))
  },
  recorded: (device, range) => get(`history?device=${encodeURIComponent(device)}&range=${range}`),
  historySize: () => get('history/size'),
  pastAlerts: (from, to) => get(`alerts?from=${Math.floor(from)}&to=${Math.ceil(to)}`),
  muteAlert: (key, hours) => send('PUT', 'alerts/mute', { key, hours }),
  unmuteAlert: (key) => send('DELETE', 'alerts/mute', { key }),
  alertSettings: () => get('alerts/settings'),
  saveAlertSettings: (options, rules) => send('PUT', 'alerts/settings', { options, rules }),
  addTarget: (form) => send('POST', 'alerts/targets', form),
  changeTarget: (id, serious) => send('PUT', `alerts/targets/${id}`, { serious }),
  removeTarget: (id) => send('DELETE', `alerts/targets/${id}`),
  testTarget: (id) => send('POST', `alerts/targets/${id}/test`),
  saveHeartbeat: (address) => send('PUT', 'alerts/heartbeat', { address }),
  guestDetails: (guest) => get(`guests/${guest}`),
  guestTasks: (guest) => get(`guests/${guest}/tasks`),
  taskLog: (host, taskId, guestId) => get(`hosts/${host}/tasks/${encodeURIComponent(taskId)}/log${guestId ? `?guest=${guestId}` : ''}`),
  seenDevices: () => get('firewall/devices'),
  hostTasks: (host, onlyFailed) => get(`hosts/${host}/tasks?failed=${onlyFailed}`),
  journal: (host) => get(`hosts/${host}/journal`),
  system: (host) => get(`hosts/${host}/system`),
  backups: (host) => get(`hosts/${host}/backups`),
  updates: (host) => get(`hosts/${host}/updates`),
  saveProfile: (guest, profile) => send('PUT', `guests/${guest}/profile`, profile),
  saveNasProfile: (item, profile) => send('PUT', 'nas/profile', { ...item, server: numberOf(item.server), profile }),
  imageUpdates: () => get('images'),
  setImageUpdates: (automatic) => send('PUT', 'images', { automatic }),
  checkImages: () => send('POST', 'images/check', {}),
  saveSigns: (signs) => send('PUT', 'signs', signs),
  saveBrand: (brand) => send('PUT', 'brand', brand),
  searchIcons: (query) => get(`icons?search=${encodeURIComponent(query)}`),
  uploadIcon: async (file) => (await upload('icons', file)).id,
  iconUrl: (id) => `/api/icons/${encodeURIComponent(id)}`,
  connections: () => get('proxmox'),
  connectServer: (form, connection) => (connection ? send('PUT', `proxmox/${connection}`, form) : send('POST', 'proxmox', form)),
  disconnectServer: (connection) => send('DELETE', `proxmox/${connection}`),
  nas: () => get('nas'),
  nasLog: (server, query) => get(`${nasPath(server)}/log?${logPart(query)}`),
  appLog: (item, query) => get(`${nasPath(item.server)}/apps/${encodeURIComponent(item.name)}/log?${logPart(query)}`),
  nasStops: (server) => get(`${nasPath(server)}/stops`),
  connectNas: (kind, code, server) => send('POST', 'nas', { kind, code, server }),
  connectTrueNas: (form, server) => send('POST', 'nas/truenas', { ...form, server }),
  connectBackupServer: (form, server) => send('POST', 'nas/pbs', { ...form, server }),
  nasBackups: (server) => get(`nas/${server}/backups`),
  disconnectNas: (server) => send('DELETE', `nas/${server}`),
  snmp: (device) => get(device),
  ups: () => get('ups'),
  connectUps: (address, name) => send('PUT', 'ups', { address, name }),
  disconnectUps: () => send('DELETE', 'ups'),
  websites: () => get('websites'),
  addWebsite: (name, address, icon) => send('POST', 'websites', { name, address, icon }),
  changeWebsite: (id, name, address, icon) => send('PUT', `websites/${id}`, { name, address, icon }),
  removeWebsite: (id) => send('DELETE', `websites/${id}`),
  powerCuts: () => get('ups/cuts'),
  connectSnmp: (device, address, community) => send('PUT', device, { address, community }),
  disconnectSnmp: (device) => send('DELETE', device),
  reportSetup: (address) => get(`firewall/reports?address=${encodeURIComponent(address)}`),
  packets: ({ before, action, search, limit }) =>
    get(`firewall/packets?action=${action}&limit=${limit}&search=${encodeURIComponent(search)}${before ? `&before=${Math.round(before)}` : ''}`),
  packetTotals: () => get('firewall/packets/totals'),
  firewallLog: (query, topic) => get(`firewall/log?topic=${topic}&${logPart(query)}`),
  powerGuest,
  backupGuest: (guest) => send('POST', `guests/${guest}/backup`, {}),
  powerNasItem: ({ server, kind, name }, action) => send('POST', `${nasPath(server)}/power`, { kind, name, action }),
  openConsole: (guest) => openSocket(`guests/${guest}/console`),
  control: (permission) => get(controlPath(permission)),
  enableControl: (permission, code) => send('PUT', controlPath(permission), { code }),
  disableControl: (permission) => send('DELETE', controlPath(permission)),
}
