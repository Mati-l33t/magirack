import { create } from 'zustand'
import { ApiError, readSession, send, startSession } from '../data/api'
import { isDemo } from '../data/source'
import type { Brand } from '../data/types'
import { prefersReducedMotion } from './motion'

/** How long the sign-in page takes to leave while the rack starts up. */
export const OPENING_SECONDS = 0.9

type Phase =
  | 'checking'
  | 'unreachable'
  | 'setup'
  | 'login'
  /** The password was right, now a code is needed. */
  | 'code'
  /** Signed in, while the sign-in page fades away. */
  | 'opening'
  | 'open'

interface SessionState {
  phase: Phase
  /** MagiRack runs in a Docker container. */
  docker: boolean
  /** Signed in with the password that can only look. */
  viewOnly: boolean
  brand: Brand
  busy: boolean
  error: string | null
  /** Characters in the password field, shown as lights on the rack. */
  typed: number
  /** Failed attempts, so the scene can react to each of them. */
  rejections: number
  check: () => Promise<void>
  setTyped: (typed: number) => void
  signIn: (password: string) => Promise<void>
  /** Finishes signing in with a code from the authenticator app. */
  confirm: (code: string) => Promise<void>
  setUp: (code: string, password: string) => Promise<void>
  signOut: () => Promise<void>
  lock: () => void
}

export const isLocked = ({ phase }: Pick<SessionState, 'phase'>) => phase !== 'opening' && phase !== 'open'

/** Hides what the view-only login may not use. The server refuses it as well. */
export const useIsOwner = () => useSession((state) => !state.viewOnly)
export const isOwner = () => !useSession.getState().viewOnly

export const useSession = create<SessionState>((set, get) => {
  /** Kept until the code is right, because both are sent together. */
  let password = ''

  const enter = async (path: 'login' | 'setup', body: object) => {
    if (get().busy) return
    set({ busy: true, error: null })
    try {
      await startSession(path, body)
      const { viewOnly, brand } = await readSession()
      set({ viewOnly, brand })
    } catch (error) {
      const { message, status, codeNeeded } = error as ApiError
      if (codeNeeded) {
        set({ busy: false, phase: 'code', typed: 0 })
        return
      }
      set(({ rejections }) => ({ busy: false, error: message, rejections: rejections + 1 }))
      if (status === 409) set({ phase: 'login' })
      return
    }
    password = ''
    set({ busy: false, typed: 0, phase: 'opening' })
    setTimeout(() => set({ phase: 'open' }), prefersReducedMotion() ? 0 : OPENING_SECONDS * 1000)
  }

  return {
    phase: isDemo ? 'open' : 'checking',
    docker: false,
    viewOnly: false,
    brand: { name: '', logo: '' },
    busy: false,
    error: null,
    typed: 0,
    rejections: 0,
    check: async () => {
      if (isDemo) return
      try {
        const { signedIn, setupNeeded, docker, viewOnly, brand } = await readSession()
        set({ docker, viewOnly, brand, phase: signedIn ? 'open' : setupNeeded ? 'setup' : 'login' })
      } catch {
        set({ phase: 'unreachable' })
      }
    },
    setTyped: (typed) => set({ typed }),
    signIn: (given) => {
      password = given
      return enter('login', { password })
    },
    confirm: (code) => enter('login', { password, code }),
    setUp: (code, password) => enter('setup', { code, password }),
    signOut: async () => {
      await send('POST', 'logout')
      get().lock()
    },
    lock: () => {
      password = ''
      set({ phase: 'login', error: null, typed: 0 })
    },
  }
})
