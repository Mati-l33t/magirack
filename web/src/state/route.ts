import type { DeviceId, DockerId, NasItem, NeighbourId, ServerId } from '../data/types'

export type { DeviceId, DockerId, ServerId }
export const SETTINGS = ['proxmox', 'nas', 'docker', 'pfsense', 'switch', 'ups', 'alerts', 'appearance', 'install', 'account', 'about'] as const
export type SettingsSection = (typeof SETTINGS)[number]
/** Saved links can still have the names from before. */
const FORMER_SETTINGS: Record<string, SettingsSection> = { openmediavault: 'nas' }
/** Pages of the overview on the screen of the rack console. */
export const BOARDS = ['servers', 'map'] as const
export type BoardId = (typeof BOARDS)[number]

export interface Route {
  /** Device page, or null for the rack. */
  device: DeviceId | null
  /** Part of the device page, or empty for the first one. */
  section: string
  /** VM or container opened on the server page. */
  guestKey: string | null
  /** Container or virtual machine opened on the page of the NAS or a Docker server. */
  nasItem: NasItem | null
  /** Part of the settings page, or null while it is closed. */
  settings: SettingsSection | null
  /** The list of alerts is open. */
  alerts: boolean
  /** Page of the overview, or null while it is closed. */
  board: BoardId | null
  /** The overview or the rack fills the display, for example of a tablet on the wall. */
  wall: boolean
}

const PATHS: Record<NeighbourId, string> = {
  nas: 'storage',
  firewall: 'firewall',
  switch: 'switch',
  ups: 'ups',
}

export const serverDevice = (id: string): ServerId => `server/${id}`
export const isServer = (device: DeviceId): device is ServerId => device.startsWith('server/')
/** ID of the server, which is empty for the place of the first one until it is known. */
export const serverOf = (device: ServerId) => device.slice('server/'.length)
export const dockerDevice = (id: number): DockerId => `docker/${id}`
export const isDocker = (device: DeviceId): device is DockerId => device.startsWith('docker/')
/** Number of the Docker server. */
export const dockerOf = (device: DockerId) => Number(device.slice('docker/'.length))
const pathOf = (device: DeviceId) => (isServer(device) || isDocker(device) ? device : PATHS[device])

/** Splits an address into the device and the rest, as in "server/1.pve/104". */
function parseDevice(address: string): { device: DeviceId | null; rest: string[] } {
  const [path, ...rest] = address.replace(/^#?\/?/, '').split('/')
  if (path === 'server') {
    const named = /^\d+\../.test(rest[0] ?? '')
    return { device: serverDevice(named ? rest[0] : ''), rest: named ? rest.slice(1) : rest }
  }
  if (path === 'docker') return { device: /^\d+$/.test(rest[0] ?? '') ? dockerDevice(Number(rest[0])) : null, rest: rest.slice(1) }
  return { device: (Object.keys(PATHS) as NeighbourId[]).find((id) => PATHS[id] === path) ?? null, rest }
}

const NAS_ITEMS: NasItem['kind'][] = ['container', 'vm', 'lxc']

/** A popup was opened from the page behind it. */
let popupOpenedHere = false
let settingsOpenedFrom = ''
const WALL = '#/wall'
const WALL_RACK = `${WALL}/rack`
/** Where device pages lead back to: the rack, or the overview they were opened from. */
let home = '#/'

export function readRoute(): Route {
  const { device, rest } = parseDevice(location.hash)
  const [detail, name] = rest
  const [path] = location.hash.replace(/^#\/?/, '').split('/')
  const server = device && isServer(device) ? serverOf(device) : ''
  const guestKey = server && /^\d+$/.test(detail ?? '') ? `${server.split('.')[0]}.${detail}` : null
  const docker = device && isDocker(device) ? dockerOf(device) : 0
  const kind = (device === 'nas' || docker > 0) && name ? NAS_ITEMS.find((id) => id === detail) : undefined
  const nasItem = kind ? { server: docker, kind, name: decodeURIComponent(name) } : null
  const section = device && guestKey === null && !nasItem ? (detail ?? '') : ''
  const settings = path === 'settings' ? (SETTINGS.find((id) => id === detail) ?? FORMER_SETTINGS[detail] ?? SETTINGS[0]) : null
  const wall = path === 'wall'
  const board = (wall && detail !== 'rack') || path === 'screen' ? (BOARDS.find((id) => id === detail) ?? BOARDS[0]) : null
  return { device, section, guestKey, nasItem, settings, board, wall, alerts: path === 'alerts' }
}

/** Completes an address from before there could be several servers. Returns false when it names one. */
export function completeAddress(first: ServerId) {
  const { device, rest } = parseDevice(location.hash)
  if (device !== serverDevice('')) return false
  location.replace(`#/${[first, ...rest].join('/')}`)
  return true
}

/** Opens an address inside the app, such as "/server/1.pve/backups". */
export function openPage(page: string) {
  const { device, board } = readRoute()
  popupOpenedHere = device !== null || board !== null
  location.hash = page
}

export function openSettings(section: SettingsSection = SETTINGS[0]) {
  if (readRoute().settings === null) settingsOpenedFrom = location.hash
  location.hash = `/settings/${section}`
}

export function closeSettings() {
  location.hash = settingsOpenedFrom || '/'
}

export const openAlerts = () => openPage('/alerts')

/** Without a device it opens the rack, which keeps filling the display when it did before. */
export function openRoute(device: DeviceId | null) {
  location.hash = device ? `/${pathOf(device)}` : home.startsWith(WALL) ? WALL_RACK : '/'
}

/** Opens the overview on the screen of the rack console, or on the whole display. */
export function openBoard(board: BoardId = BOARDS[0], wall = false) {
  const path = wall ? '/wall' : '/screen'
  location.hash = board === BOARDS[0] ? path : `${path}/${board}`
}

/** Remembers the rack or the overview as the place that device pages lead back to. */
export function rememberHome({ device, settings, alerts }: Route) {
  if (device === null && settings === null && !alerts) home = location.hash
}

/** Lets the rack or the overview fill the display, or puts it back into its window. */
export function setWall(wall: boolean) {
  const { board } = readRoute()
  if (board) openBoard(board, wall)
  else location.hash = wall ? WALL_RACK : '/'
}

/** The browser has its own ways to leave the full display. */
export function followDisplay() {
  if (document.fullscreenElement) return
  if (readRoute().wall) setWall(false)
  else if (home.startsWith(WALL)) home = home === WALL_RACK ? '#/' : home.replace(WALL, '#/screen')
}

export function leaveDevice() {
  location.hash = home
}

/** The device that an address belongs to. */
export const deviceOfPage = (page: string) => parseDevice(page).device

/** An empty section opens the first one. */
export function openSection(device: DeviceId, section: string) {
  location.hash = section ? `/${pathOf(device)}/${section}` : `/${pathOf(device)}`
}

/** Address of a VM or container, by the ID of its server. */
export const guestPage = (host: string, id: number) => `/${serverDevice(host)}/${id}`

export function openGuestRoute(host: string, id: number) {
  openPage(guestPage(host, id))
}

export function openNasItem({ server, kind, name }: NasItem) {
  openPage(`/${pathOf(server > 0 ? dockerDevice(server) : 'nas')}/${kind}/${encodeURIComponent(name)}`)
}

/** Steps back to the page the popup was opened from, so the browser history stays clean. */
export function closePopup() {
  const { device } = readRoute()
  if (popupOpenedHere) history.back()
  else location.replace(device ? `#/${pathOf(device)}` : '#/')
  popupOpenedHere = false
}
