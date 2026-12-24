import { demoStrain } from './demoLog'
import type { Container, Custom, Machine, NasDisk, NasStatus, Profile } from './types'
import { wave } from './wave'

const DAY = 86_400
const GIB = 1024 ** 3
const TIB = 1024 ** 4
/** Day on which the images of the demo were built. */
const BUILT = Date.UTC(2026, 10, 20) / 1000

const CONTAINERS: [name: string, image: string, icon: string, port: number, memory: number, running?: boolean][] = [
  ['jellyfin', 'jellyfin/jellyfin:10', 'jellyfin', 8096, 1.4],
  ['sonarr', 'linuxserver/sonarr:4', 'sonarr', 8989, 0.3],
  ['radarr', 'linuxserver/radarr:5', 'radarr', 7878, 0.35],
  ['qbittorrent', 'linuxserver/qbittorrent:5', 'qbittorrent', 8080, 0.8],
  ['syncthing', 'syncthing/syncthing:2', 'syncthing', 8384, 0.2],
  ['paperless', 'paperless-ngx/paperless-ngx:2', 'paperless-ngx', 8000, 0.9],
  ['old-wiki', 'dokuwiki/dokuwiki:2024', 'dokuwiki', 8090, 0, false],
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
}

const profiles = new Map<string, Profile>([
  ['paperless', { name: 'Documents', apps: [{ name: 'Paperless', url: 'https://documents.example.org', icon: 'paperless-ngx' }] }],
])

export const setDemoNasProfile = (name: string, profile: Profile) => void profiles.set(name, profile)

function customOf(name: string): Custom {
  const profile = profiles.get(name)
  return { title: profile?.name ?? '', ownIcon: profile?.icon ?? '', apps: profile?.apps ?? [] }
}

const changes = new Map<string, { running: boolean; since: number }>()

/** Records that a container or machine was started or stopped, from now on. */
export function setDemoNasPower(name: string, running: boolean) {
  changes.set(name, { running, since: Date.now() / 1000 })
}

const changeOf = (name: string, time: number) => {
  const change = changes.get(name)
  return change && change.since <= time ? change : null
}

function container(time: number, entry: (typeof CONTAINERS)[number], index: number): Container {
  const [name, image, icon, port, memory, initially = true] = entry
  const [version, newest] = VERSIONS[name]
  const change = changeOf(name, time)
  const running = change?.running ?? initially
  const age = change ? `${Math.max(1, Math.round(time - change.since))} seconds` : running ? `${3 + index} days` : '5 weeks'
  return {
    id: name,
    name,
    image,
    project: 'media',
    running,
    health: running ? 'ok' : 'unknown',
    status: running ? `Up ${age}` : `Exited (0) ${age} ago`,
    cpu: running ? wave(time, index + 120, 60) * 0.12 : null,
    memory: running ? (memory || 0.1) * GIB : null,
    icon,
    links: running ? [{ port, url: `http://192.0.2.20:${port}` }] : [],
    version,
    created: BUILT - index * 6 * DAY,
    notes: 'https://github.com/',
    update: newest ? { id: newest, version: newest, created: BUILT + 9 * DAY, tag: '', rebuild: false } : null,
    ...customOf(name),
  }
}

function machine(time: number, name: string, cores: number, memory: number, initially: boolean): Machine {
  const running = changeOf(name, time)?.running ?? initially
  return {
    name,
    kind: 'vm',
    running,
    state: running ? 'running' : 'stopped',
    cores,
    cpu: running ? wave(time, 130, 80) * 0.3 : null,
    memoryUsed: running ? memory * 0.78 * GIB : 0,
    memoryTotal: memory * GIB,
    ...customOf(name),
  }
}

export const demoNas = (time: number, disks: NasDisk[]): NasStatus => ({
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
  containers: CONTAINERS.map((entry, index) => container(time, entry, index)),
  machines: [machine(time, 'windows-11', 4, 8, true), machine(time, 'test-lab', 2, 4, false)],
  problem: null,
})
