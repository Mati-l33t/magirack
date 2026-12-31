import type { BoxId, DeviceId, DockerId, NasId, NasItem, NeighbourId, ServerId } from '../data/types'

export type { BoxId, DeviceId, DockerId, NasId, ServerId }
export const SETTINGS = ['proxmox', 'backup-server', 'nas', 'docker', 'pfsense', 'switch', 'ups', 'websites', 'add', 'alerts', 'appearance', 'install', 'account', 'about'] as const
export type SettingsSection = (typeof SETTINGS)[number]
/** Saved links can still have the names from before. */
const FORMER_SETTINGS: Record<string, SettingsSection> = { openmediavault: 'nas' }
/** Pages of the overview on the screen of the rack console. */
export const BOARDS = ['servers', 'map'] as const
export type BoardId = (typeof BOARDS)[number]
/** Pages next to the rack that are not about a device in it. */
export const PANELS = ['alerts', 'websites'] as const
export type PanelId = (typeof PANELS)[number]

export interface Route {
  /** Device page, or null for the rack. */
  device: DeviceId | null
  /** Part of the device page, or empty for the first one. */
  section: string
  /** VM or container opened on the server page. */
  guestKey: string | null
  /** Container or virtual machine opened on the page of a NAS or a Docker server. */
  nasItem: NasItem | null
  /** Part of the settings page, or null while it is closed. */
  settings: SettingsSection | null
  /** Page that is not about a device, or null while none is open. */
  panel: PanelId | null
  /** Page of the overview, or null while it is closed. */
  board: BoardId | null
  /** The overview or the rack fills the display, for example of a tablet on the wall. */
  wall: boolean
}

const NEIGHBOURS: NeighbourId[] = ['firewall', 'switch', 'ups']
/** Address of the first NAS. Others have their number behind it. */
const STORAGE = 'storage'

export const serverDevice = (id: string): ServerId => `server/${id}`
export const isServer = (device: DeviceId): device is ServerId => device.startsWith('server/')
/** ID of the server, which is empty for the place of the first one until it is known. */
export const serverOf = (device: ServerId) => device.slice('server/'.length)
export const dockerDevice = (id: number): DockerId => `docker/${id}`
export const isDocker = (device: DeviceId): device is DockerId => device.startsWith('docker/')
export const nasDevice = (id: number): NasId => (id === 0 ? 'nas' : `nas/${id}`)
export const isNas = (device: DeviceId): device is NasId => device === 'nas' || device.startsWith('nas/')
export const isBox = (device: DeviceId): device is BoxId => isNas(device) || isDocker(device)
export const numberOf = (box: BoxId) => Number(box.split('/')[1] ?? 0)
const pathOf = (device: DeviceId) => (isNas(device) ? device.replace('nas', STORAGE) : device)

/** Splits an address into the device and the rest, as in "server/1.pve/104". */
function parseDevice(address: string): { device: DeviceId | null; rest: string[] } {
  const [path, ...rest] = address.replace(/^#?\/?/, '').split('/')
  if (path === 'server') {
    const named = /^\d+\../.test(rest[0] ?? '')
    return { device: serverDevice(named ? rest[0] : ''), rest: named ? rest.slice(1) : rest }
  }
  const numbered = /^\d+$/.test(rest[0] ?? '')
  if (path === 'docker') return { device: numbered ? dockerDevice(Number(rest[0])) : null, rest: rest.slice(1) }
  if (path === STORAGE) return { device: nasDevice(numbered ? Number(rest[0]) : 0), rest: numbered ? rest.slice(1) : rest }
  return { device: NEIGHBOURS.find((id) => id === path) ?? null, rest }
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
  const box = device && isBox(device) ? device : null
  const kind = name ? NAS_ITEMS.find((id) => id === detail) : undefined
  const nasItem = box && kind ? { server: box, kind, name: decodeURIComponent(name) } : null
  const section = device && guestKey === null && !nasItem ? (detail ?? '') : ''
  const settings = path === 'settings' ? (SETTINGS.find((id) => id === detail) ?? FORMER_SETTINGS[detail] ?? SETTINGS[0]) : null
  const wall = path === 'wall'
  const board = (wall && detail !== 'rack') || path === 'screen' ? (BOARDS.find((id) => id === detail) ?? BOARDS[0]) : null
  return { device, section, guestKey, nasItem, settings, board, wall, panel: PANELS.find((id) => id === path) ?? null }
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

export function openSettings(section: SettingsSection) {
  if (readRoute().settings === null) settingsOpenedFrom = location.hash
  location.hash = `/settings/${section}`
}

export function closeSettings() {
  location.hash = settingsOpenedFrom || '/'
}

export const openPanel = (panel: PanelId) => openPage(`/${panel}`)
/** Whether an address leads to a page that is not about a device. */
export const isPanelPage = (page: string, panel: PanelId) => page === `/${panel}`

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
export function rememberHome({ device, settings, panel }: Route) {
  if (device === null && settings === null && panel === null) home = location.hash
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
  openPage(`/${pathOf(server)}/${kind}/${encodeURIComponent(name)}`)
}

/** Steps back to the page the popup was opened from, so the browser history stays clean. */
export function closePopup() {
  const { device } = readRoute()
  if (popupOpenedHere) history.back()
  else location.replace(device ? `#/${pathOf(device)}` : '#/')
  popupOpenedHere = false
}
