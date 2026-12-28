import type { AlertOptions, AlertRules, AlertSettings, Attention, PastAlert, TargetForm } from './types'

const MINUTE = 60
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

const opened = Date.now() / 1000

/** The last time that the clock showed two at night, when the backups run. */
function lastNight() {
  const night = new Date(opened * 1000)
  night.setHours(2, 12, 0, 0)
  const time = night.getTime() / 1000
  return time > opened ? time - DAY : time
}

type Invented = Omit<PastAlert, 'id' | 'startedAt' | 'endedAt' | 'device'> & {
  /** Server that it is about, or empty. */
  host?: string
  start: number
  /** Seconds that it took. Left out while it is still there. */
  length?: number
}

const FIRST = '1.pve1'
const INVENTED: Invented[] = [
  { key: 'backup', host: FIRST, level: 'failed', title: 'Last backup failed: dns', page: `/server/${FIRST}/backups`, start: lastNight() },
  { key: 'disk', level: 'warning', title: 'Storage disk in bay 7 is running hot', page: '/storage', start: opened - 5.4 * HOUR },
  { key: 'cpu', host: FIRST, level: 'warning', title: 'CPU 1 is at 88 °C', page: `/server/${FIRST}`, start: opened - 9.2 * HOUR, length: 14 * MINUTE },
  { key: 'cpu', host: FIRST, level: 'warning', title: 'CPU 2 is at 86 °C', page: `/server/${FIRST}`, start: opened - 1.3 * DAY, length: 6 * MINUTE },
  { key: 'nas', level: 'failed', title: 'The NAS does not respond', page: '/storage', start: opened - 2.6 * DAY, length: 9 * MINUTE },
  { key: 'stopped', host: FIRST, level: 'warning', title: 'Not running: wiki', page: `/server/${FIRST}`, start: opened - 4.1 * DAY, length: 47 * MINUTE },
  { key: 'full', host: FIRST, level: 'warning', title: 'local-lvm is 87% full', page: `/server/${FIRST}/storage`, start: opened - 11.5 * DAY, length: 2.2 * DAY },
  { key: 'backup', host: FIRST, level: 'failed', title: 'Last backup failed: photos', page: `/server/${FIRST}/backups`, start: lastNight() - 16 * DAY, length: DAY },
  { key: 'firewall', level: 'failed', title: 'pfSense does not respond', page: '/firewall', start: opened - 23.3 * DAY, length: 3 * MINUTE },
]

const mutes = new Map<string, { until: number }>()

export function muteDemoAlert(key: string, hours: number) {
  mutes.set(key, { until: hours > 0 ? Date.now() / 1000 + hours * HOUR : 0 })
}

export const unmuteDemoAlert = (key: string) => void mutes.delete(key)

const endOf = ({ start, length }: Invented) => (length === undefined ? null : start + length)

/** What needed a look at a time. */
export const demoAttention = (time: number): Attention[] =>
  INVENTED.filter((alert) => alert.start <= time && time < (endOf(alert) ?? Infinity)).map(({ key, host = '', level, title, page, start }) => {
    const muted = mutes.get(key)
    return { id: key, host, level, title, page, since: start, muted: muted && (muted.until === 0 || muted.until > time) ? muted : null }
  })

export const demoPastAlerts = (from: number, to: number): PastAlert[] =>
  INVENTED.flatMap((alert, index) => {
    const { key, host = '', level, title, page, start } = alert
    const endedAt = endOf(alert)
    if (start > to || (endedAt ?? Infinity) < from) return []
    return { id: index + 1, key, device: host.split('.')[1] ?? '', level, title, page, startedAt: start, endedAt }
  }).sort((a, b) => b.startedAt - a.startedAt)

let settings: AlertSettings = {
  targets: [{ id: 'phone', kind: 'ntfy', name: 'My phone', place: 'ntfy.sh', serious: false, sentAt: lastNight() + 2 * MINUTE, problem: '' }],
  heartbeat: { place: '', sentAt: null, problem: '' },
  options: { wait: 2, solved: true, updates: true, quiet: { on: false, from: 23 * 60, to: 7 * 60, urgent: true, zone: '' }, link: '' },
  rules: { processor: 85, storage: 85, guestDisk: 90, stoppedGuests: true, missingBackups: true },
}

export const demoAlertSettings = () => settings
export const demoLimits = () => ({ processor: settings.rules.processor })

export const saveDemoAlertSettings = (options: AlertOptions, rules: AlertRules) => void (settings = { ...settings, options, rules })

const now = () => Date.now() / 1000

/** Nothing is sent in the demo, so only the list changes. */
export function addDemoTarget({ kind, name, serious, address, to }: TargetForm) {
  const place = to || (URL.canParse(address) ? new URL(address).host : 'api.telegram.org')
  settings = { ...settings, targets: [...settings.targets, { id: crypto.randomUUID(), kind, name, place, serious, sentAt: now(), problem: '' }] }
}

export function changeDemoTarget(id: string, change: { serious?: boolean; sentAt?: number }) {
  settings = { ...settings, targets: settings.targets.map((target) => (target.id === id ? { ...target, ...change } : target)) }
}

export const removeDemoTarget = (id: string) => void (settings = { ...settings, targets: settings.targets.filter((target) => target.id !== id) })

export function saveDemoHeartbeat(address: string) {
  settings = { ...settings, heartbeat: { place: address && new URL(address).host, sentAt: address ? now() : null, problem: '' } }
}
