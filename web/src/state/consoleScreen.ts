import { useEffect, useState, useSyncExternalStore } from 'react'
import { create } from 'zustand'
import layout from '../scene/layout.json'
import { useApp } from './app'

/** Distances of an area from the edges of the window, in pixels. */
export interface Insets {
  top: number
  right: number
  bottom: number
  left: number
}

interface ConsoleScreenState {
  /** The part of the page that is laid onto the screen of the rack console: the sign-in form or the overview. */
  page: HTMLElement | null
  /** The rack is drawn, so the page has its place. */
  ready: boolean
  /** The browser cannot show the rack. */
  failed: boolean
  /** Finds the screen of the console in the window. Null while nobody can see it. */
  locate: (() => Insets | null) | null
}

export const useConsoleScreen = create<ConsoleScreenState>(() => ({ page: null, ready: false, failed: false, locate: null }))

/** Small windows keep the form outside of the rack, where it stays large enough to use. */
export const fitsConsole = (width: number, height: number) => width >= 700 && height >= 560

/** World size around the console that stays visible on the sign-in page. */
export const SIGN_IN_FIT = { width: 4.5, height: 3.9 }
/** Size of the page on the screen of the console, as in app.css. */
export const SIGN_IN_PAGE = { width: 800, height: 500 }
/** Middle and width of that screen on the sign-in page, seen from the middle of the window in world size. */
const SIGN_IN_SCREEN = { x: -0.155, y: -0.775, width: 3.3 }

/** Where the sign-in form will be on the console, so that it does not have to wait for the rack. */
export function signInPlace(width: number, height: number) {
  const pixels = Math.min(width / SIGN_IN_FIT.width, height / SIGN_IN_FIT.height)
  const scale = (SIGN_IN_SCREEN.width * pixels) / SIGN_IN_PAGE.width
  return {
    x: width / 2 + SIGN_IN_SCREEN.x * pixels - (SIGN_IN_PAGE.width * scale) / 2,
    y: height / 2 + SIGN_IN_SCREEN.y * pixels - (SIGN_IN_PAGE.height * scale) / 2,
    scale,
  }
}

/** Height of the top bar, as in app.css. */
export const TOP_BAR = 64
/** World size that stays visible around the screen while the overview is open. */
export const CLOSE_UP = { width: 4.2, height: 2.74 }
/** The overview needs this many pixels on the screen of the console. */
const SMALLEST_BOARD = 860

/** Size of the console screen in pixels once the camera is close to it. */
export function boardSize(width: number, height: number) {
  const scale = Math.min(width / CLOSE_UP.width, (height - TOP_BAR) / CLOSE_UP.height)
  const { screen } = layout.console
  return { width: Math.round(screen.width * scale), height: Math.round(screen.height * scale) }
}

export const fitsBoard = (width: number, height: number) => boardSize(width, height).width >= SMALLEST_BOARD

const watchSize = (update: () => void) => {
  window.addEventListener('resize', update)
  return () => window.removeEventListener('resize', update)
}

/** Answers a question about the window size, again after every change. */
export const useWindowFits = (fits: (width: number, height: number) => boolean) =>
  useSyncExternalStore(watchSize, () => fits(window.innerWidth, window.innerHeight))

/** Time that the camera needs to be back at the whole rack. */
const RETURN_MS = 2200

/** True while the overview is open, and until the camera is back at the whole rack. */
export function useOverviewNear() {
  const open = useApp((state) => state.board !== null)
  const [near, setNear] = useState(open)
  if (open && !near) setNear(true)
  useEffect(() => {
    if (open) return
    const timer = setTimeout(() => setNear(false), RETURN_MS)
    return () => clearTimeout(timer)
  }, [open])
  return open || near
}

/** Whether the overview is on the console, in front of the whole app, or closed. */
export function useBoardPlace(): 'console' | 'window' | null {
  const { board, wall } = useApp()
  const failed = useConsoleScreen((state) => state.failed)
  const fits = useWindowFits(fitsBoard)
  if (board === null) return null
  return wall || failed || !fits ? 'window' : 'console'
}
