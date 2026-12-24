import { create } from 'zustand'

/** Chrome and Edge send this event when the app can be installed. */
interface InstallEvent extends Event {
  prompt: () => Promise<{ outcome: 'accepted' | 'dismissed' }>
}

interface InstallState {
  event: InstallEvent | null
  installed: boolean
  install: () => Promise<void>
}

const standalone = window.matchMedia('(display-mode: standalone)')

export const useInstall = create<InstallState>((set, get) => ({
  event: null,
  installed: standalone.matches,
  install: async () => {
    const result = await get().event?.prompt()
    // The browser allows each event to be used once.
    set({ event: null, installed: result?.outcome === 'accepted' })
  },
}))

window.addEventListener('beforeinstallprompt', (event) => {
  event.preventDefault()
  useInstall.setState({ event: event as InstallEvent })
})
window.addEventListener('appinstalled', () => useInstall.setState({ installed: true }))
