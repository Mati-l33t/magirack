import type { Website } from './types'
import { wave } from './wave'

const DAY = 86_400
const opened = Date.now() / 1000

/** Outages are how many days ago they began, and how many days they lasted. */
const SITES: { name: string; icon: string; address: string; delay: number; days: number | null; outages: [age: number, length: number][] }[] = [
  { name: 'Photos', icon: 'immich', address: 'https://photos.example.com', delay: 62, days: 61, outages: [[0.42, 0.03]] },
  { name: 'Cloud', icon: 'nextcloud', address: 'https://cloud.example.com/login', delay: 148, days: 61, outages: [[0.42, 0.03], [3.2, 0.2], [17.1, 1.1]] },
  { name: 'Blog', icon: 'ghost', address: 'https://blog.example.com', delay: 34, days: 38, outages: [] },
  { name: 'Router', icon: 'openwrt', address: 'http://192.0.2.1', delay: 9, days: null, outages: [[8.6, 0.05]] },
]

export const demoWebsites = (time: number): Website[] =>
  SITES.map(({ name, icon, address, delay, days, outages }, index) => {
    const outage = outages.find(([age, length]) => time >= opened - age * DAY && time < opened - (age - length) * DAY)
    return {
      id: index + 1,
      name,
      icon,
      address,
      problem: outage ? { title: 'Error 502', since: opened - outage[0] * DAY } : null,
      delay: delay * (0.85 + wave(time, 300 + index, 60) * 0.4),
      certificate: days === null ? null : { ends: Math.round(opened + days * DAY), trusted: true, health: 'ok' },
    }
  })
