import { create } from 'zustand'
import { get, send } from '../data/api'
import type { ReleaseStatus } from '../data/types'
import { readRoute } from './route'
import { isOwner } from './session'

const REFRESH = 30 * 60_000
const FOLLOW = 1500

interface ReleaseState {
  status: ReleaseStatus | null
  checking: boolean
  error: string | null
  load: () => Promise<void>
  check: () => Promise<void>
  install: () => Promise<void>
  setAutomatic: (automatic: boolean) => Promise<void>
}

export const isInstalling = ({ status }: Pick<ReleaseState, 'status'>) =>
  status?.progress?.state === 'waiting' || status?.progress?.state === 'installing'

let following = 0
let lastVersion = ''

export const useRelease = create<ReleaseState>((set, read) => {
  /** MagiRack restarts during an update, so failed requests are expected here. */
  const follow = () => {
    clearTimeout(following)
    following = window.setTimeout(async () => {
      const status = await get<ReleaseStatus>('release').catch(() => null)
      if (status && status.version !== import.meta.env.VERSION) return location.reload()
      if (status) set({ status })
      if (isInstalling(read())) follow()
    }, FOLLOW)
  }

  const attempt = async (action: () => Promise<void>) => {
    set({ error: null })
    try {
      await action()
    } catch (problem) {
      set({ error: (problem as Error).message })
    }
  }

  return {
    status: null,
    checking: false,
    error: null,
    load: async () => {
      // A failed request is tried again later. The live feed already tells when MagiRack is gone.
      const status = await get<ReleaseStatus>('release').catch(() => null)
      if (!status) return
      // Nobody reloads a display on the wall, so it moves to a new version by itself.
      if (readRoute().wall && lastVersion && lastVersion !== status.version) return location.reload()
      lastVersion = status.version
      if (!isOwner()) return set({ status: null })
      set({ status })
      if (isInstalling(read())) follow()
    },
    check: async () => {
      set({ checking: true })
      await attempt(async () => {
        await send('POST', 'release/check')
        await read().load()
      })
      set({ checking: false })
    },
    install: () =>
      attempt(async () => {
        await send('POST', 'release/install')
        await read().load()
      }),
    setAutomatic: (automatic) =>
      attempt(async () => {
        await send('PUT', 'release', { automatic })
        await read().load()
      }),
  }
})

/** Keeps the status fresh while the app is open. */
export function watchReleases() {
  const { load } = useRelease.getState()
  load()
  const timer = setInterval(load, REFRESH)
  return () => {
    clearInterval(timer)
    clearTimeout(following)
  }
}
