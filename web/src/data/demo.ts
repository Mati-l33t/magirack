import { demoAttention, demoLimits } from './demoAlerts'
import { demoDetails } from './demoFirewall'
import { DEMO_BACKUPS, demoBackupServer } from './demoBackups'
import { DEMO_DOCKER, demoDocker, demoNas } from './demoNas'
import { demoUps } from './demoUps'
import { demoWebsites } from './demoWebsites'
import type { App, DeviceId, Disk, FirewallStatus, Guest, HostStatus, Profile, SeenDevice, SignChanges, SwitchPort, Telemetry, Update } from './types'
import { wave } from './wave'

/**
 * Simulated telemetry. Every value is a pure function of time, so any moment
 * can be sampled again and history can be filled in on demand.
 */
const DAY = 86_400
const GIB = 1024 ** 3
const TIB = 1024 ** 4

type DemoGuest = [name: string, kind: Guest['kind'], load: number, memoryGb: number, running?: boolean]

const GUESTS: DemoGuest[] = [
  ['home-assistant', 'vm', 0.18, 4],
  ['media-server', 'lxc', 0.62, 8],
  ['photos', 'lxc', 0.45, 8],
  ['cameras', 'lxc', 0.71, 6],
  ['reverse-proxy', 'lxc', 0.06, 1],
  ['dns', 'lxc', 0.04, 1],
  ['database', 'lxc', 0.27, 4],
  ['git', 'lxc', 0.09, 2],
  ['documents', 'lxc', 0.12, 2],
  ['workstation', 'vm', 0.35, 12],
  ['test-lab', 'vm', 0, 8, false],
  ['downloads', 'lxc', 0.3, 2],
  ['passwords', 'lxc', 0.03, 1],
  ['metrics', 'lxc', 0.22, 2],
  ['game-server', 'vm', 0.54, 8],
  ['archive', 'lxc', 0, 2, false],
]

interface DemoHost {
  /** Number of the connection. Servers of a cluster share it, and with it the IDs of their guests. */
  connection: number
  name: string
  cluster: string
  processor: string
  memoryGb: number
  disks: number
  firstId: number
  guests: DemoGuest[]
}

/** A cluster and servers of their own. */
const HOSTS: DemoHost[] = [
  { connection: 1, name: 'pve1', cluster: 'homelab', processor: '2 × 6-core processor', memoryGb: 72, disks: 8, firstId: 100, guests: GUESTS },
  {
    connection: 1,
    name: 'pve2',
    cluster: 'homelab',
    processor: '8-core processor',
    memoryGb: 64,
    disks: 4,
    firstId: 120,
    guests: [
      ['windows', 'vm', 0.41, 16],
      ['mail', 'lxc', 0.08, 4],
      ['wiki', 'lxc', 0.05, 2],
      ['build-runner', 'vm', 0.66, 12],
      ['dns-2', 'lxc', 0.03, 1],
      ['feeds', 'lxc', 0.07, 1],
      ['playground', 'vm', 0, 8, false],
    ],
  },
  {
    connection: 2,
    name: 'attic',
    cluster: '',
    processor: '4-core processor',
    memoryGb: 32,
    disks: 2,
    firstId: 100,
    guests: [
      ['offsite-copy', 'lxc', 0.22, 4],
      ['printer', 'lxc', 0.02, 1],
      ['weather', 'lxc', 0.09, 1],
      ['dashboard', 'lxc', 0.14, 2],
    ],
  },
  { connection: 3, name: 'lab', cluster: '', processor: '16-core processor', memoryGb: 128, disks: 6, firstId: 200, guests: [['kubernetes-1', 'vm', 0.5, 16], ['kubernetes-2', 'vm', 0.46, 16], ['kubernetes-3', 'vm', 0.43, 16]] },
  { connection: 4, name: 'garage', cluster: '', processor: '4-core processor', memoryGb: 16, disks: 1, firstId: 100, guests: [['3d-printer', 'lxc', 0.12, 2], ['tools', 'lxc', 0.03, 1]] },
  { connection: 5, name: 'office', cluster: '', processor: '6-core processor', memoryGb: 32, disks: 2, firstId: 100, guests: [['files', 'lxc', 0.11, 4], ['phone', 'vm', 0.06, 2]] },
]
const USUAL_HOSTS = 3

/** Another number of servers can be tried with "?demo&servers=5". */
function chosenHosts() {
  const wanted = Number(new URLSearchParams(location.search).get('servers'))
  return HOSTS.slice(0, wanted >= 1 ? wanted : USUAL_HOSTS)
}
const hosts = chosenHosts()
const idOf = ({ connection, name }: DemoHost) => `${connection}.${name}`

const STORAGES: [name: string, type: string, capacityTb: number, fill: number, content: string[]][] = [
  ['local', 'dir', 0.1, 0.34, ['iso', 'vztmpl']],
  ['local-lvm', 'lvmthin', 3.4, 0.57, ['images', 'rootdir']],
  ['nas-backup', 'nfs', 12, 0.71, ['backup']],
]

export const DEMO_UPDATES: Update[] = [
  { package: 'libssl3t64', title: 'Secure Sockets Layer toolkit', installed: '3.5.1-1', available: '3.5.4-1' },
  { package: 'proxmox-widget-toolkit', title: 'Core widgets of the web interface', installed: '5.1.2', available: '5.1.5' },
  { package: 'pve-manager', title: 'Proxmox VE management tools', installed: '9.1.2', available: '9.1.4' },
]

const LINKS: Record<number, [device: string, speed: number, traffic: number, powered?: boolean]> = {
  1: ['gateway', 1000, 610],
  11: ['nas', 1000, 340],
  12: ['Office desktop', 1000, 60],
  17: ['Access point', 1000, 120, true],
  20: ['Camera, driveway', 100, 9, true],
  22: ['Camera, garden', 100, 8, true],
}
const RACK_PORTS: Record<number, DeviceId> = { 1: 'firewall', 11: 'nas' }
/** Ports of the servers, the first one first. */
const HOST_PORTS = [9, 13, 15, 7, 5, 3]
hosts.forEach((host, index) => {
  LINKS[HOST_PORTS[index]] = [host.name, 1000, 420 / (index + 1)]
  RACK_PORTS[HOST_PORTS[index]] = `server/${idOf(host)}`
})
const MAX_FAN_SPEED = 12_000
const COPPER_PORTS = 24
const FIBER_PORTS = 2

const clamp = (value: number, low = 0, high = 1) => Math.min(high, Math.max(low, value))

function disk(time: number, seed: number, id: string, capacity: number, fill: number, warm = 0): Disk {
  return {
    id,
    model: '',
    capacity: capacity * TIB,
    used: capacity * fill * TIB,
    lifeLeft: null,
    temperature: 31 + warm + wave(time, seed, 240) * 6,
    activity: clamp(wave(time, seed, 23) * 1.5 - 0.5),
    health: warm > 12 ? 'warning' : 'ok',
  }
}

const app = (name: string, icon: string, port: number): App => ({ name, icon, url: `http://192.0.2.10:${port}` })

const profiles = new Map<string, Profile>([
  ['1.100', { name: '', apps: [app('Home Assistant', 'home-assistant', 8123)] }],
  ['1.101', { name: '', apps: [app('Jellyfin', 'jellyfin', 8096), app('Seerr', 'seerr', 5055)] }],
  ['1.102', { name: '', apps: [app('Immich', 'immich', 2283)] }],
  ['1.103', { name: '', apps: [app('Frigate', 'frigate', 5000)] }],
  ['1.105', { name: '', apps: [app('AdGuard Home', 'adguard-home', 3000)] }],
  ['1.107', { name: '', apps: [app('Forgejo', 'forgejo', 3000)] }],
  ['1.112', { name: '', apps: [app('Vaultwarden', 'vaultwarden', 8080)] }],
])

export const setDemoProfile = (key: string, profile: Profile) => void profiles.set(key, profile)

/** A backup server can be tried with "?demo&backups". */
const hasBackupServer = new URLSearchParams(location.search).has('backups')

/** Devices in the second rack can be tried with "?demo&second=nas,switch". */
const second = (new URLSearchParams(location.search).get('second') ?? '').split(',').filter(Boolean)
let signs: SignChanges = { servers: {}, nas: {}, firewall: '', switch: '', ups: '', racks: Object.fromEntries(second.map((id) => [id, 2])) }

export const setDemoSigns = (changed: SignChanges) => void (signs = { ...changed, servers: { ...signs.servers, ...changed.servers }, nas: { ...signs.nas, ...changed.nas }, racks: { ...signs.racks, ...changed.racks } })

const powerChanges = new Map<string, { running: boolean; since: number }[]>()

/** Records that a guest was started or stopped, from now on. */
export function setDemoPower(key: string, running: boolean) {
  powerChanges.set(key, [...(powerChanges.get(key) ?? []), { running, since: Date.now() / 1000 }])
}

const demoBackups = new Map<string, { taskId: string; startedAt: number; seconds: number }>()

/** Records that a backup of a guest starts now. */
export const setDemoBackup = (key: string, taskId: string, seconds: number) => void demoBackups.set(key, { taskId, startedAt: Date.now() / 1000, seconds })

/** Like in Proxmox, only a virtual machine has a percentage. */
function runningBackup(key: string, kind: Guest['kind'], time: number): Guest['backup'] {
  const backup = demoBackups.get(key)
  if (!backup || time < backup.startedAt || time >= backup.startedAt + backup.seconds) return undefined
  const { taskId, startedAt, seconds } = backup
  return { taskId, waiting: false, startedAt, progress: kind === 'vm' ? Math.floor(((time - startedAt) / seconds) * 100) / 100 : null, usual: seconds }
}

const NETWORKS: [name: string, device: string, address: string, devices: number, share: number][] = [
  ['WAN', 'igb0', '198.51.100.24', 1, 1],
  ['CAMERAS', 'igb1.30', '10.30.0.1', 6, 0.05],
  ['GUESTS', 'igb1.20', '10.20.0.1', 3, 0.12],
  ['LAN', 'igb1', '192.0.2.1', 34, 0.83],
]

function demoFirewall(time: number): FirewallStatus {
  const download = 12 + wave(time, 90, 60) ** 2 * 620
  const upload = 6 + wave(time, 91, 80) ** 2 * 140
  return {
    name: 'gateway',
    version: '2.8.1',
    uptime: 203 * DAY + (time % DAY),
    cpu: 0.05 + wave(time, 94, 40) * 0.2,
    download,
    upload,
    blockedPerMinute: Math.round(18 + wave(time, 92, 100) * 64),
    states: Math.round(1800 + wave(time, 93, 300) * 2400),
    statesLimit: 400_000,
    newPerMinute: Math.round(240 + wave(time, 95, 70) * 380),
    memoryUsed: (1.3 + wave(time, 96, 300) * 0.3) * GIB,
    memoryTotal: 8 * GIB,
    diskUsed: 6.2 * GIB,
    diskTotal: 108 * GIB,
    networks: NETWORKS.map(([name, device, address, devices, share], index) => ({
      name,
      device,
      addresses: [address],
      internet: index === 0,
      up: true,
      speed: 1000,
      devices,
      // What comes in from the internet leaves again towards the other networks.
      received: (index === 0 ? download : upload) * share,
      sent: (index === 0 ? upload : download) * share,
      blockedPerMinute: Math.round((index === 0 ? 18 : 4 * share) + wave(time, 92 + index, 100) * (index === 0 ? 64 : 9 * share)),
      errors: 0,
    })),
    services: ['DHCP Service', 'DNS Resolver', 'Gateway Monitoring Daemon', 'NTP clock sync', 'OpenVPN client: Office', 'OpenVPN server: Phones', 'pfBlockerNG', 'Secure Shell Daemon'].map(
      (name) => ({ name, state: 'running' as const }),
    ),
    details: demoDetails(time, download),
    problem: null,
  }
}

const DEVICE_NAMES = ['laptop-anna', 'phone-anna', 'living-room-tv', 'printer', 'thermostat', 'speaker-kitchen', 'desktop', 'tablet']

/** The VMs and containers, and other devices in the house. */
export function demoSeenDevices(time: number): SeenDevice[] {
  const hardware = (last: number) => `02:00:5e:10:00:${last.toString(16).padStart(2, '0')}`
  const guests = sampleDemo(time).hosts.flatMap((host, position) =>
    host.guests.flatMap(({ id, name, address }, index) =>
      address ? [{ address, name, page: `/server/${host.id}/${id}`, network: 'LAN', hardware: hardware(16 * position + index), note: '', fixed: true }] : [],
    ),
  )
  const others = NETWORKS.slice(1).flatMap(([network, , address, devices]) =>
    Array.from({ length: network === 'LAN' ? Math.max(0, devices - guests.length) : devices }, (_, index) => ({
      address: address.replace(/\d+$/, String(101 + index)),
      name: network === 'LAN' ? (DEVICE_NAMES[index] ?? '') : `${network === 'CAMERAS' ? 'camera' : 'guest'}-${index + 1}`,
      page: '',
      note: '',
      fixed: network === 'CAMERAS',
      network,
      hardware: hardware(150 + index),
    })),
  )
  return [...others.filter(({ network }) => network !== 'LAN'), ...guests, ...others.filter(({ network }) => network === 'LAN')]
}

function demoGuest(time: number, host: DemoHost, position: number, index: number): Guest {
  const [name, kind, load, memoryGb, initiallyRunning = true] = host.guests[index]
  const id = host.firstId + index
  const key = `${host.connection}.${id}`
  const seed = index + position * 37
  const change = powerChanges.get(key)?.findLast(({ since }) => since <= time)
  const running = change?.running ?? initiallyRunning
  const activity = load || 0.2
  const profile = profiles.get(key)
  return {
    key,
    id,
    name: profile?.name || name,
    proxmoxName: name,
    kind,
    running,
    cores: Math.max(1, Math.min(8, Math.round(memoryGb / 2))),
    cpu: running ? clamp(activity * (0.5 + wave(time, seed + 3, 70) * 0.95), 0.01) : 0,
    memoryUsed: running ? memoryGb * (0.45 + 0.35 * wave(time, seed + 11, 400)) * GIB : 0,
    memoryTotal: memoryGb * GIB,
    diskUsed: memoryGb * 4 * (0.35 + ((index * 7) % 10) * 0.05) * GIB,
    diskTotal: memoryGb * 4 * GIB,
    received: running ? activity * 90 * wave(time, seed + 120, 40) : 0,
    sent: running ? activity * 60 * wave(time, seed + 140, 55) : 0,
    address: running ? `192.0.2.${20 + position * 20 + index}` : null,
    uptime: !running ? 0 : change ? time - change.since : (3 + ((index * 11) % 40)) * DAY + (time % DAY),
    tags: [],
    apps: profile?.apps ?? [],
    self: false,
    backup: runningBackup(key, kind, time),
  }
}

/** MagiRack runs on the first server, so only that one has temperatures, fans and power. */
function demoHost(time: number, host: DemoHost, position: number): HostStatus {
  const guests = host.guests.map((_, index) => demoGuest(time, host, position, index))
  const active = guests.reduce((sum, guest) => sum + guest.cpu, 0) / guests.length
  const cpu = clamp(0.08 + active * 1.25)
  const cpuTemperatures = position > 0 ? [] : [0, 1].map((socket) => 41 + cpu * 38 + wave(time, socket + 20, 90) * 5)
  const airflow = clamp(0.25 + (Math.max(...cpuTemperatures) - 45) / 60)
  return {
    id: idOf(host),
    name: host.name,
    sign: signs.servers[idOf(host)] ?? '',
    cluster: host.cluster,
    control: { guests: true, consoles: true, backups: 'nas-backup' },
    problem: null,
    model: position > 0 ? '' : '2U dual-socket server',
    processor: host.processor,
    version: '9.1',
    uptime: (47 - position * 9) * DAY + (time % DAY),
    cpu,
    cpuTemperatures,
    fanSpeeds: position > 0 ? [] : Array.from({ length: 6 }, (_, index) => clamp(airflow + wave(time, index + 30, 50) * 0.06) * MAX_FAN_SPEED),
    memoryUsed: 6 * GIB + guests.reduce((sum, guest) => sum + guest.memoryUsed, 0),
    memoryTotal: host.memoryGb * GIB,
    power: position > 0 ? null : 142 + cpu * 170,
    updates: position > 0 ? 0 : DEMO_UPDATES.length,
    storages: STORAGES.map(([name, type, capacity, fill, content]) => ({
      name,
      type,
      online: true,
      used: capacity * fill * TIB,
      capacity: capacity * TIB,
      content,
      shared: type === 'nfs',
    })),
    pools: [],
    disks: Array.from({ length: host.disks }, (_, index) => ({
      ...disk(time, index + 60 + position * 9, `Bay ${index + 1}`, 0.6, 0.4 + ((index * 5) % 7) * 0.05),
      temperature: position > 0 ? null : 31 + wave(time, index + 60, 240) * 6,
      model: '2.5-inch SSD',
      kind: 'ssd',
      use: 'LVM',
      lifeLeft: 0.97 - index * 0.04,
    })),
    guests,
  }
}

export function sampleDemo(time: number): Telemetry {
  const nasDisks = Array.from({ length: 12 }, (_, index) => ({
    ...disk(time, index + 40, `sd${String.fromCharCode(97 + index)}`, 8, index < 6 ? 0.74 : 0.61, index === 6 ? 26 : 0),
    model: '8 TB NAS disk',
    kind: 'hdd' as const,
    use: index < 6 ? 'media' : 'backup',
    hours: 9000 + index * 1700,
    note: index === 6 ? 'Running hot' : '',
  }))

  const ports = Array.from({ length: COPPER_PORTS + FIBER_PORTS }, (_, index): SwitchPort => {
    const number = index + 1
    const [device = null, speed = null, traffic = 0, powered = false] = LINKS[number] ?? []
    return {
      number,
      kind: number > COPPER_PORTS ? 'fiber' : 'copper',
      speed,
      device,
      rack: RACK_PORTS[number] ?? '',
      devices: device ? 1 : 0,
      powered,
      received: traffic * wave(time, index + 160, 35) ** 2,
      sent: traffic * 0.6 * wave(time, index + 190, 48) ** 2,
    }
  })

  return {
    time,
    hosts: hosts.map((host, position) => demoHost(time, host, position)),
    nasServers: [demoNas(time, nasDisks, signs.nas[0] ?? ''), ...(hasBackupServer ? [demoBackupServer(time, signs.nas[DEMO_BACKUPS] ?? '')] : [])],
    dockers: [demoDocker(time, signs.nas[DEMO_DOCKER] ?? '')],
    firewall: demoFirewall(time),
    switch: {
      name: 'switch',
      model: '24-port PoE switch',
      uptime: 88 * DAY + (time % DAY),
      ports,
      powerUsed: 14 + wave(time, 230, 90) * 4,
      powerTotal: 170,
      problem: null,
    },
    ups: demoUps(time),
    websites: demoWebsites(time),
    signs: { firewall: signs.firewall, switch: signs.switch, ups: signs.ups },
    racks: signs.racks,
    limits: demoLimits(),
    attention: demoAttention(time),
  }
}
