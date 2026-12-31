import type { Order } from '../state/control'
import type { Guest, GuestTask } from './types'

export type DemoTask = GuestTask & { output: string[] }

const HOUR = 3600
const DAY = 86_400

const POWER_TASKS: Record<Order, { label: string; seconds: number }> = {
  start: { label: 'Start', seconds: 2.5 },
  shutdown: { label: 'Shut down', seconds: 3.5 },
  reboot: { label: 'Restart', seconds: 5 },
  stop: { label: 'Force stop', seconds: 1 },
  backup: { label: 'Backup', seconds: 20 },
}

export const powerTask = (action: Order) => POWER_TASKS[action]

function backup(guest: Guest, startedAt: number, failed: boolean): DemoTask {
  const gigabytes = (guest.diskUsed ?? 0) / 1024 ** 3
  const size = (gigabytes * 0.46).toFixed(2)
  return {
    id: `backup-${startedAt}`,
    label: 'Backup',
    startedAt,
    duration: failed ? 4 : 60 + gigabytes * 9,
    user: 'root@pam',
    status: failed ? 'failed' : 'ok',
    output: [
      `INFO: starting new backup job: vzdump ${guest.id} --mode snapshot --compress zstd`,
      `INFO: Starting Backup of ${guest.kind === 'vm' ? 'VM' : 'CT'} ${guest.id}`,
      ...(failed
        ? [`ERROR: Backup of ${guest.id} failed - storage 'backup' is not online`, 'INFO: Failed at the storage check']
        : [`INFO: ${guest.kind === 'vm' ? 'VM' : 'CT'} name: ${guest.name}`, 'INFO: creating archive', `INFO: archive file size: ${size} GB`]),
      failed ? 'TASK ERROR: job errors' : 'TASK OK',
    ],
  }
}

/** Earlier tasks of a guest: nightly backups, a snapshot and its last start. */
export function pastTasks(guest: Guest, now: number): DemoTask[] {
  const lastNight = Math.floor(now / DAY) * DAY + 2 * HOUR + guest.id * 7
  const backups = Array.from({ length: 6 }, (_, index) =>
    backup(guest, lastNight - (index + (lastNight > now ? 1 : 0)) * DAY, guest.name === 'dns' && index === 0),
  )
  const snapshotAt = lastNight - 2.6 * DAY
  const startedAt = now - Math.max(guest.uptime, 8 * DAY)
  const tasks: DemoTask[] = [
    ...backups,
    {
      id: 'snapshot',
      label: 'Snapshot',
      startedAt: snapshotAt,
      duration: 3,
      user: 'admin@pve',
      status: 'ok',
      output: [`snapshotting 'local-lvm:vm-${guest.id}-disk-0'`, 'TASK OK'],
    },
    {
      id: 'start',
      label: 'Start',
      startedAt,
      duration: 2,
      user: 'root@pam',
      status: 'ok',
      output: ['TASK OK'],
    },
  ]
  return tasks.sort((a, b) => b.startedAt - a.startedAt)
}
