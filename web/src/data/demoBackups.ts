import type { BackupGroup, BackupJob, BackupList, NasStatus } from './types'
import { wave } from './wave'

const HOUR = 3600
const DAY = 24 * HOUR
const GIB = 1024 ** 3
const TIB = 1024 ** 4
export const DEMO_BACKUPS = 2
export const BACKUP_SYSTEM = 'Proxmox Backup Server'

/** Every night at two. */
const lastNight = (time: number) => Math.floor((time - 2 * HOUR) / DAY) * DAY + 2 * HOUR

type Machine = [kind: BackupGroup['kind'], id: string, name: string, size: number, broken?: number]
const MACHINES: Machine[] = [
  ['vm', '100', 'home-assistant', 32],
  ['lxc', '101', 'media-server', 14],
  ['lxc', '102', 'photos', 210],
  ['lxc', '104', 'reverse-proxy', 1.4],
  ['lxc', '106', 'database', 22, 1],
  ['vm', '109', 'workstation', 128],
  ['host', 'laptop', '', 86],
]
const OFFSITE = ['102', '106', 'laptop']

const groups = (time: number): BackupGroup[] => [
  ...MACHINES.map(([kind, id, note, size, broken = 0], index) => ({
    store: 'main', namespace: '', kind, id, note, count: 14, newest: lastNight(time) + index * 240, size: size * GIB, verified: 13, broken,
  })),
  ...MACHINES.filter(([, id]) => OFFSITE.includes(id)).map(([kind, id, note, size], index) => ({
    store: 'offsite', namespace: '', kind, id, note, count: 4, newest: lastNight(time) - 2 * DAY + index * 300, size: size * GIB, verified: 0, broken: 0,
  })),
]

function jobs(time: number): BackupJob[] {
  const night = lastNight(time)
  const job = (label: string, subject: string, startedAt: number, duration: number, message = ''): BackupJob => ({
    id: `${label} ${subject} ${startedAt}`, label, subject, startedAt, duration, status: message ? 'failed' : 'ok', message,
  })
  return [
    job('Verify', 'main', night + 2 * HOUR, 5400, 'verification failed - please check the log for details'),
    job('Garbage collection', 'main', night + 1.5 * HOUR, 1260),
    job('Prune', 'main', night + HOUR, 12),
    ...MACHINES.map(([kind, id], index) => job('Backup', `${{ vm: 'VM ', lxc: 'LXC ', host: '' }[kind]}${id} in main`, night + index * 240, 60 + index * 34)).reverse(),
    job('Sync', 'offsite', night - 2 * DAY, 4300),
  ]
}

export const demoBackupList = (time: number): BackupList => ({
  stores: [
    { name: 'main', note: '', used: 3.1 * TIB, size: 7.2 * TIB, saved: 21.4, fullAt: time + 410 * DAY, problem: '' },
    { name: 'offsite', note: 'Copy in the garage', used: 1.2 * TIB, size: 3.6 * TIB, saved: 8.9, fullAt: null, problem: '' },
  ],
  groups: groups(time),
  jobs: jobs(time),
})

export function demoBackupServer(time: number, sign: string): NasStatus {
  const list = groups(time)
  return {
    id: DEMO_BACKUPS,
    sign,
    control: false,
    system: BACKUP_SYSTEM,
    name: 'vault',
    model: '',
    version: '4.2.16',
    processor: '4-core processor',
    cores: 4,
    kernel: '6.17.13-2-pve',
    uptime: 61 * DAY + (time % DAY),
    cpu: 0.03 + wave(time, 171, 90) * 0.12,
    temperature: null,
    memoryUsed: (2.1 + wave(time, 172, 300) * 0.6) * GIB,
    memoryTotal: 8 * GIB,
    used: 4.3 * TIB,
    capacity: 10.8 * TIB,
    received: 1 + wave(time, 173, 60) * 14,
    sent: wave(time, 174, 60) * 6,
    updates: 0,
    restart: false,
    logs: false,
    crashed: false,
    disks: [1, 2].map((bay) => ({
      id: `sd${'ab'[bay - 1]}`, model: '8 TB hard disk', serial: '', kind: 'hdd', use: 'main', capacity: 7.2 * TIB, used: 3.1 * TIB, activity: wave(time, 175 + bay, 9),
      lifeLeft: null, temperature: null, health: 'ok' as const, hours: null, note: '',
    })),
    fileSystems: [
      { name: 'main', type: 'datastore', used: 3.1 * TIB, capacity: 7.2 * TIB },
      { name: 'offsite', type: 'datastore', used: 1.2 * TIB, capacity: 3.6 * TIB },
    ],
    arrays: [],
    services: [{ name: 'proxmox-backup-proxy', description: '', state: 'running' }],
    containers: [],
    machines: [],
    backups: { machines: MACHINES.length, count: list.reduce((sum, { count }) => sum + count, 0), newest: Math.max(...list.map(({ newest }) => newest)), failed: ['Verify of main'], missing: [] },
    problem: null,
  }
}
