import type { Order } from '../state/control'

const number = (value: number, digits = 0) =>
  value.toLocaleString('en', { minimumFractionDigits: digits, maximumFractionDigits: digits })

export const percent = (ratio: number) => `${number(ratio * 100)}%`
/** Share of the time in which something worked. Only without any problem it says 100%. */
export function availability(share: number) {
  const digits = share >= 0.999 ? 2 : 1
  // Shares like 0.979 are stored as a little less than that, which must not cost a whole digit.
  const rounded = Math.floor(share * 100 * 10 ** digits + 1e-6) / 10 ** digits
  return share === 1 ? '100%' : `${number(rounded, digits)}%`
}
/** Short times with one digit more. */
export const milliseconds = (value: number) => `${number(value, value < 20 ? 1 : 0)} ms`
export const watts = (value: number) => `${number(value)} W`
export const volts = (value: number) => `${number(value)} V`
export const degrees = (value: number) => `${number(value)} °C`
export const rotations = (value: number) => `${number(value)} rpm`

const UNITS = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']

/** Uses steps of 1024, like Proxmox. */
export function bytes(value: number) {
  const step = value < 1 ? 0 : Math.min(UNITS.length - 1, Math.floor(Math.log2(value) / 10))
  const scaled = value / 1024 ** step
  return `${number(scaled, step > 2 && scaled < 10 ? 1 : 0)} ${UNITS[step]}`
}

export function megabits(value: number) {
  if (value >= 1000) return `${number(value / 1000, 1)} Gbit/s`
  if (value >= 10 || value === 0) return `${number(value)} Mbit/s`
  return value >= 0.1 ? `${number(value, 1)} Mbit/s` : `${number(value * 1000)} kbit/s`
}
export const count = (value: number) => number(value)

export function duration(seconds: number) {
  const days = Math.floor(seconds / 86_400)
  const hours = Math.floor((seconds % 86_400) / 3600)
  if (days > 0) return `${days} d ${hours} h`
  const minutes = Math.floor((seconds % 3600) / 60)
  if (hours > 0) return `${hours} h ${minutes} min`
  return minutes > 0 ? `${minutes} min ${Math.floor(seconds % 60)} s` : `${Math.floor(seconds)} s`
}

export function moment(seconds: number) {
  return new Date(seconds * 1000).toLocaleString('en-GB', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })
}

export const clock = (seconds: number) =>
  new Date(seconds * 1000).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })

/** Day of the week with the time, as in "Tue 22 Dec, 14:20". */
export const weekday = (seconds: number) =>
  new Date(seconds * 1000).toLocaleString('en-GB', { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })

/** Length of a time in one unit that is easy to read, as in "3 hours". */
export function span(seconds: number) {
  const [size, unit] = seconds < 3600 ? [60, 'minute'] : seconds < 86_400 ? [3600, 'hour'] : [86_400, 'day']
  const amount = Math.max(1, Math.round(seconds / size))
  return `${amount} ${unit}${amount === 1 ? '' : 's'}`
}

export const date = (seconds: number) =>
  new Date(seconds * 1000).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })

export function ago(seconds: number) {
  const age = Date.now() / 1000 - seconds
  if (age < 60) return 'just now'
  if (age < 3600) return `${Math.floor(age / 60)} min ago`
  if (age < 86_400) return `${Math.floor(age / 3600)} h ago`
  const days = Math.floor(age / 86_400)
  return days === 1 ? 'yesterday' : `${days} days ago`
}

export const PENDING_LABEL: Record<Order, string> = {
  start: 'Starting',
  shutdown: 'Shutting down',
  reboot: 'Restarting',
  stop: 'Stopping',
  backup: 'Backing up',
}
