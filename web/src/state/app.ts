import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import { isDemo } from '../data/source'
import type { StoredRange } from '../data/source'
import type { NasItem, NeighbourId, RackNumbers } from '../data/types'
import { usualKeyboard } from '../data/keyboards'
import type { KeyboardId } from '../data/keyboards'
import { leaveDisplay } from './display'
import { closePopup, completeAddress, followDisplay, isDocker, isNas, isServer, openGuestRoute, openRoute, readRoute, rememberHome } from './route'
import type { DeviceId, DockerId, NasId, Route, ServerId, SettingsSection } from './route'

export type { DeviceId }
export type Theme = 'dark' | 'light'
export type Quality = 'auto' | 'high' | 'low'
export type IntegrationId = NeighbourId
/** Period shown in charts. */
export type Range = 'live' | StoredRange

/** Limits of the text size in consoles, in pixels. */
export const SMALLEST_TEXT = 9
export const LARGEST_TEXT = 24

interface Preferences {
  theme: Theme
  quality: Quality
  range: Range
  /** Device pages cover the rack instead of standing next to it. */
  fullscreen: boolean
  consoleTextSize: number
  /** Keyboard that is set inside the virtual machines, for typing texts there. */
  guestKeyboard: KeyboardId
  /** Lit names next to the devices in the rack. */
  signs: boolean
  /** Version whose note on the start page was closed. */
  hiddenUpdate: string
  integrations: Record<IntegrationId, boolean>
  /** Servers seen last, so that the rack has its size before the data arrives. */
  servers: ServerId[]
  nasServers: NasId[]
  dockers: DockerId[]
  /** Rack of each device that is not in the first one. */
  racks: RackNumbers
}

type Machines = Pick<Preferences, 'servers' | 'nasServers' | 'dockers' | 'racks'>

interface AppState extends Preferences, Pick<Route, 'board' | 'wall' | 'panel'> {
  heat: boolean
  /** Device, sign or console screen below the pointer. */
  hovered: DeviceId | 'console' | null
  selected: DeviceId | null
  /** Server that was opened last. */
  lastServer: ServerId | null
  lastNas: NasId | null
  lastDocker: DockerId | null
  section: string
  guestKey: string | null
  nasItem: NasItem | null
  settings: SettingsSection | null
  setTheme: (theme: Theme) => void
  toggleHeat: () => void
  setQuality: (quality: Quality) => void
  setRange: (range: Range) => void
  setFullscreen: (fullscreen: boolean) => void
  setConsoleTextSize: (size: number) => void
  setGuestKeyboard: (keyboard: KeyboardId) => void
  setSigns: (signs: boolean) => void
  setHovered: (hovered: AppState['hovered']) => void
  hideUpdate: (version: string) => void
  select: (device: DeviceId | null) => void
  openGuest: (host: string, id: number) => void
  closeGuest: () => void
  setIntegration: (id: IntegrationId, enabled: boolean) => void
  setMachines: (machines: Machines) => void
}

/** A server opens only to show where its heat is. */
export const showsInside = ({ selected, heat }: Pick<AppState, 'selected' | 'heat'>) =>
  selected !== null && (isServer(selected) || isDocker(selected)) && heat

/** Whether a page hides the whole rack. */
export const coversRack = ({ selected, fullscreen }: Pick<AppState, 'selected' | 'fullscreen'>) => selected !== null && fullscreen

/** Devices next to the servers. The live data switches them on, the demo has them all. */
const INTEGRATIONS: Preferences['integrations'] = { firewall: isDemo, switch: isDemo, ups: isDemo }

export const useApp = create<AppState>()(
  persist(
    (set) => ({
      theme: 'dark',
      quality: 'auto',
      range: 'live',
      fullscreen: false,
      consoleTextSize: 13,
      guestKeyboard: usualKeyboard(),
      signs: true,
      hiddenUpdate: '',
      heat: false,
      hovered: null,
      selected: readRoute().device,
      lastServer: null,
      lastNas: null,
      lastDocker: null,
      section: readRoute().section,
      guestKey: readRoute().guestKey,
      nasItem: readRoute().nasItem,
      settings: readRoute().settings,
      board: readRoute().board,
      wall: readRoute().wall,
      panel: readRoute().panel,
      integrations: INTEGRATIONS,
      servers: [],
      nasServers: [],
      dockers: [],
      racks: {},
      setTheme: (theme) => set({ theme }),
      // The heat shows on the rack, so turning it on uncovers the rack.
      toggleHeat: () =>
        set(({ heat, fullscreen, selected }) => ({ heat: !heat, fullscreen: fullscreen && (heat || selected === null) })),
      setQuality: (quality) => set({ quality }),
      setRange: (range) => set({ range }),
      setFullscreen: (fullscreen) => set({ fullscreen }),
      setConsoleTextSize: (consoleTextSize) => set({ consoleTextSize }),
      setGuestKeyboard: (guestKeyboard) => set({ guestKeyboard }),
      setSigns: (signs) => set({ signs }),
      setHovered: (hovered) => set({ hovered }),
      hideUpdate: (hiddenUpdate) => set({ hiddenUpdate }),
      select: openRoute,
      openGuest: openGuestRoute,
      closeGuest: closePopup,
      setIntegration: (id, enabled) => set(({ integrations }) => ({ integrations: { ...integrations, [id]: enabled } })),
      setMachines: (machines) => set(machines),
    }),
    {
      name: isDemo ? 'magirack-demo' : 'magirack',
      partialize: ({ theme, quality, range, fullscreen, consoleTextSize, guestKeyboard, signs, hiddenUpdate, integrations, servers, nasServers, dockers, racks }): Preferences => ({
        theme,
        quality,
        range,
        fullscreen,
        consoleTextSize,
        guestKeyboard,
        signs,
        hiddenUpdate,
        integrations,
        servers,
        nasServers,
        dockers,
        racks,
      }),
      merge: (stored, initial) => {
        const saved = stored as Partial<Preferences> | undefined
        return { ...initial, ...saved, integrations: { ...INTEGRATIONS, ...saved?.integrations } }
      },
    },
  ),
)

/** Keeps the selection in step with the address. The demo leaves pages whose integration is off. */
export function followRoute() {
  const sync = () => {
    const { integrations, servers, lastServer, lastNas, lastDocker } = useApp.getState()
    if (servers.length > 0 && completeAddress(servers[0])) return
    const route = readRoute()
    const { device, section, guestKey, nasItem, settings, board, wall, panel } = route
    const server = device !== null && isServer(device) ? device : null
    const nas = device !== null && isNas(device) ? device : null
    const docker = device !== null && isDocker(device) ? device : null
    const available = !isDemo || device === null || server !== null || nas !== null || docker !== null || integrations[device as IntegrationId]
    if (!available) return openRoute(null)
    rememberHome(route)
    if (!wall && device === null && settings === null && panel === null) leaveDisplay()
    useApp.setState({ selected: device, lastServer: server ?? lastServer, lastNas: nas ?? lastNas, lastDocker: docker ?? lastDocker, section, guestKey, nasItem, settings, board, wall, panel })
  }
  sync()
  window.addEventListener('hashchange', sync)
  document.addEventListener('fullscreenchange', followDisplay)
  const unsubscribe = useApp.subscribe((state, previous) => {
    if (state.integrations !== previous.integrations || state.servers !== previous.servers) sync()
  })
  return () => {
    window.removeEventListener('hashchange', sync)
    document.removeEventListener('fullscreenchange', followDisplay)
    unsubscribe()
  }
}
