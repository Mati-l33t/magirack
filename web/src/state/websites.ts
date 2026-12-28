import type { App, Telemetry, WebsiteIcons } from '../data/types'

const originOf = (address: string) => (URL.canParse(address) ? new URL(address).origin : null)

/** Links to apps that the owner has added to guests and containers, each address once. */
export function appsOf({ hosts, nasServers, dockers }: Telemetry): App[] {
  const guests = hosts.flatMap((host) => host.guests)
  const boxes = [...nasServers, ...dockers].flatMap(({ containers, machines }) => [...containers, ...machines])
  const byOrigin = new Map<string, App>()
  for (const app of [...guests, ...boxes].flatMap(({ apps }) => apps ?? [])) {
    const origin = originOf(app.url)
    if (origin && !byOrigin.has(origin)) byOrigin.set(origin, app)
  }
  return [...byOrigin.values()]
}

/** Both lead to the same server. */
export const isSameSite = (a: string, b: string) => originOf(a) !== null && originOf(a) === originOf(b)

/** What the owner chose, else the icon of their link to the same server, else the one of the page. */
export const iconOf = ({ icon, siteIcon }: WebsiteIcons, address: string, apps: App[]) =>
  icon || apps.find((app) => app.icon && isSameSite(app.url, address))?.icon || siteIcon || ''
