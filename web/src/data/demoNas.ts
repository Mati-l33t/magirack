import { demoStrain } from './demoLog'
import type { BoxId, Container, Custom, Machine, NasDisk, NasItem, NasStatus, Profile } from './types'
import { wave } from './wave'

const DAY = 86_400
const GIB = 1024 ** 3
const TIB = 1024 ** 4
/** Day on which the images of the demo were built. */
const BUILT = Date.UTC(2026, 10, 20) / 1000

type DemoContainer = [name: string, image: string, icon: string, port: number, memory: number, running?: boolean]

const CONTAINERS: DemoContainer[] = [
  ['jellyfin', 'jellyfin/jellyfin:10', 'jellyfin', 8096, 1.4],
  ['sonarr', 'linuxserver/sonarr:4', 'sonarr', 8989, 0.3],
  ['radarr', 'linuxserver/radarr:5', 'radarr', 7878, 0.35],
  ['qbittorrent', 'linuxserver/qbittorrent:5', 'qbittorrent', 8080, 0.8],
  ['syncthing', 'syncthing/syncthing:2', 'syncthing', 8384, 0.2],
  ['paperless', 'paperless-ngx/paperless-ngx:2', 'paperless-ngx', 8000, 0.9],
  ['old-wiki', 'dokuwiki/dokuwiki:2024', 'dokuwiki', 8090, 0, false],
]

/** What runs on the Docker server. */
const DOCKER_CONTAINERS: DemoContainer[] = [
  ['portainer', 'portainer/portainer-ce:lts', 'portainer', 9443, 0.1],
  ['home-assistant', 'home-assistant/home-assistant:stable', 'home-assistant', 8123, 0.7],
  ['nginx-proxy-manager', 'jc21/nginx-proxy-manager:2', 'nginx-proxy-manager', 81, 0.2],
  ['uptime-kuma', 'louislam/uptime-kuma:2', 'uptime-kuma', 3001, 0.2],
  ['grafana', 'grafana/grafana:12', 'grafana', 3000, 0.3],
  ['postgres', 'library/postgres:17', 'postgresql', 5432, 0.4],
]

/** Version in use and the newest one. */
const VERSIONS: Record<string, [version: string, newest?: string]> = {
  jellyfin: ['10.11.4'],
  sonarr: ['4.0.16', '4.0.17'],
  radarr: ['6.0.4'],
  qbittorrent: ['5.1.4'],
  syncthing: ['2.0.12', '2.1.0'],
  paperless: ['2.20.3'],
  'old-wiki': ['2024-02-06', '2025-05-14'],
  portainer: ['2.33.5'],
  'home-assistant': ['2026.12.2', '2026.12.3'],
  'nginx-proxy-manager': ['2.13.4'],
  'uptime-kuma': ['2.0.2'],
  grafana: ['12.3.0'],
  postgres: ['17.7'],
}

/** By the server and the name. */
const keyOf = ({ server, name }: Pick<NasItem, 'server' | 'name'>) => `${server} ${name}`

const profiles = new Map<string, Profile>([
  ['nas paperless', { name: 'Documents', apps: [{ name: 'Paperless', url: 'https://documents.example.org', icon: 'paperless-ngx' }] }],
])

export const setDemoNasProfile = (item: NasItem, profile: Profile) => void profiles.set(keyOf(item), profile)

function customOf(key: string): Custom {
  const profile = profiles.get(key)
  return { title: profile?.name ?? '', ownIcon: profile?.icon ?? '', apps: profile?.apps ?? [] }
}

const changes = new Map<string, { running: boolean; since: number }>()

/** Records that a container or machine was started or stopped, from now on. */
export function setDemoNasPower(item: NasItem, running: boolean) {
  changes.set(keyOf(item), { running, since: Date.now() / 1000 })
}

const changeOf = (key: string, time: number) => {
  const change = changes.get(key)
  return change && change.since <= time ? change : null
}

function container(time: number, server: BoxId, entry: DemoContainer, index: number): Container {
  const [name, image, icon, port, memory, initially = true] = entry
  const [version, newest] = VERSIONS[name]
  const key = keyOf({ server, name })
  const change = changeOf(key, time)
  const running = change?.running ?? initially
  const age = change ? `${Math.max(1, Math.round(time - change.since))} seconds` : running ? `${3 + index} days` : '5 weeks'
  return {
    id: name,
    name,
    image,
    project: server === 'nas' ? 'media' : 'home',
    running,
    health: running ? 'ok' : 'unknown',
    status: running ? `Up ${age}` : `Exited (0) ${age} ago`,
    cpu: running ? wave(time, index + (server === 'nas' ? 120 : 140), 60) * 0.12 : null,
    memory: running ? (memory || 0.1) * GIB : null,
    icon,
    links: running ? [{ port, url: `http://192.0.2.${server === 'nas' ? 20 : 21}:${port}` }] : [],
    version,
    created: BUILT - index * 6 * DAY,
    notes: 'https://github.com/',
    update: newest ? { id: newest, version: newest, created: BUILT + 9 * DAY, tag: '', rebuild: false } : null,
    ...customOf(key),
  }
}

function machine(time: number, name: string, cores: number, memory: number, initially: boolean): Machine {
  const key = keyOf({ server: 'nas', name })
  const running = changeOf(key, time)?.running ?? initially
  return {
    name,
    kind: 'vm',
    running,
    state: running ? 'running' : 'stopped',
    cores,
    cpu: running ? wave(time, 130, 80) * 0.3 : null,
    memoryUsed: running ? memory * 0.78 * GIB : 0,
    memoryTotal: memory * GIB,
    ...customOf(key),
  }
}

export const demoNas = (time: number, disks: NasDisk[], sign: string): NasStatus => ({
  id: 0,
  sign,
  control: true,
  system: 'OpenMediaVault',
  name: 'nas',
  model: '2U storage server',
  version: '8.0 (Synchrony)',
  processor: '8-core processor',
  cores: 16,
  kernel: '6.12.57+deb13-amd64',
  uptime: 112 * DAY + (time % DAY),
  cpu: Math.max(0.08 + wave(time, 81, 70) * 0.22, demoStrain(time) * 0.96),
  temperature: 44 + wave(time, 82, 120) * 9,
  memoryUsed: Math.max(9 + wave(time, 83, 200) * 3, demoStrain(time) * 31.4) * GIB,
  memoryTotal: 32 * GIB,
  used: (29.6 + 24.4) * TIB,
  capacity: 80 * TIB,
  received: 8 + wave(time, 80, 45) * 120,
  sent: 12 + wave(time, 84, 60) * 220,
  updates: 4,
  restart: false,
  logs: true,
  crashed: false,
  disks,
  fileSystems: [
    { name: 'media', type: 'ext4', used: 29.6 * TIB, capacity: 40 * TIB },
    { name: 'backup', type: 'ext4', used: 24.4 * TIB, capacity: 40 * TIB },
    { name: 'System', type: 'ext4', used: 14 * GIB, capacity: 110 * GIB },
  ],
  arrays: [
    { name: 'md0', level: 'RAID 5', capacity: 40 * TIB, state: 'healthy', health: 'ok', progress: null, disks: disks.slice(0, 6).map(({ id }) => id), missing: 0 },
    { name: 'md1', level: 'RAID 5', capacity: 40 * TIB, state: 'checking', health: 'ok', progress: (time % 3600) / 3600, disks: disks.slice(6).map(({ id }) => id), missing: 0 },
  ],
  services: [
    { name: 'SMB/CIFS', description: '', state: 'running' },
    { name: 'NFS', description: '', state: 'running' },
    { name: 'SSH', description: '', state: 'running' },
    { name: 'Rsync', description: '', state: 'off' },
  ],
  containers: CONTAINERS.map((entry, index) => container(time, 'nas', entry, index)),
  machines: [machine(time, 'windows-11', 4, 8, true), machine(time, 'test-lab', 2, 4, false)],
  problem: null,
})

export const DEMO_DOCKER = 1
const DOCKER_DEVICE: BoxId = `docker/${DEMO_DOCKER}`

export const demoDocker = (time: number, sign: string): NasStatus => ({
  id: DEMO_DOCKER,
  sign,
  control: true,
  system: 'Debian',
  name: 'crane',
  model: 'Mini server',
  version: '13.2 (trixie)',
  processor: '8-core processor',
  cores: 8,
  kernel: '6.12.57+deb13-amd64',
  uptime: 23 * DAY + (time % DAY),
  cpu: 0.06 + wave(time, 141, 65) * 0.3,
  temperature: 46 + wave(time, 142, 110) * 10,
  memoryUsed: (5 + wave(time, 143, 240) * 2) * GIB,
  memoryTotal: 16 * GIB,
  used: 118 * GIB,
  capacity: 460 * GIB,
  received: 2 + wave(time, 144, 50) * 26,
  sent: 3 + wave(time, 145, 45) * 34,
  updates: 0,
  restart: false,
  logs: false,
  crashed: false,
  disks: [
    {
      id: 'nvme0n1', model: '500 GB NVMe', serial: '', kind: 'nvme', use: 'System', capacity: 465 * GIB, used: 118 * GIB, activity: wave(time, 146, 8),
      lifeLeft: 0.94, temperature: 41 + wave(time, 147, 200) * 6, health: 'ok', hours: 6100, note: '',
    },
  ],
  fileSystems: [{ name: 'System', type: 'ext4', used: 118 * GIB, capacity: 460 * GIB }],
  arrays: [],
  services: [
    { name: 'Docker', description: '', state: 'running' },
    { name: 'SSH', description: '', state: 'running' },
  ],
  containers: DOCKER_CONTAINERS.map((entry, index) => container(time, DOCKER_DEVICE, entry, index)),
  machines: [],
  problem: null,
})
