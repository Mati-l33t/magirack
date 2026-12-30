import type { App, RecordedPoint, Telemetry, WebsiteIcons } from '../data/types'

const originOf = (address: string) => (URL.canParse(address) ? new URL(address).origin : null)

/** Links to apps that the owner has added to guests and containers. */
export function linksOf({ hosts, nasServers, dockers }: Telemetry): App[] {
  const guests = hosts.flatMap((host) => host.guests)
  const boxes = [...nasServers, ...dockers].flatMap(({ containers, machines }) => [...containers, ...machines])
  return [...guests, ...boxes].flatMap(({ apps }) => apps ?? [])
}

/** One link for each server. */
export function appsOf(current: Telemetry): App[] {
  const byOrigin = new Map<string, App>()
  for (const app of linksOf(current)) {
    const origin = originOf(app.url)
    if (origin && !byOrigin.has(origin)) byOrigin.set(origin, app)
  }
  return [...byOrigin.values()]
}

/** Both lead to the same server. */
export const isSameSite = (a: string, b: string) => originOf(a) !== null && originOf(a) === originOf(b)

const isSamePage = (a: string, b: string) => URL.canParse(a) && URL.canParse(b) && new URL(a).href === new URL(b).href

/** What the owner chose, else the icon of their link to the same page or at least the same server, else the one of the page. */
export function iconOf({ icon, siteIcon }: WebsiteIcons, address: string, links: App[]) {
  if (icon) return icon
  const candidates = links.filter((link) => link.icon && isSameSite(link.url, address))
  return (candidates.find(({ url }) => isSamePage(url, address)) ?? candidates[0])?.icon || siteIcon || ''
}

/** The share of the recorded time in which a website worked, or null without a recording. */
export function shareOf(points: RecordedPoint[]) {
  let [up, all] = [0, 0]
  for (const point of points) {
    if (point.up === undefined) continue
    up += point.up * point.recorded
    all += point.recorded
  }
  return all === 0 ? null : up / all
}

/** Splits the recording of a period into bars. The share of one without any data is null. */
export function barsOf(points: RecordedPoint[], from: number, to: number, count: number) {
  const step = (to - from) / count
  const parts = Array.from({ length: count }, (): RecordedPoint[] => [])
  for (const point of points) parts[Math.floor((point.time - from) / step)]?.push(point)
  return parts.map((part, index) => ({ start: from + index * step, up: shareOf(part) }))
}
