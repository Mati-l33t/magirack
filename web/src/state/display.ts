import { useEffect, useState, useSyncExternalStore } from 'react'

/** Phones from Apple cannot fill their display with a page. */
export const canFillDisplay = document.fullscreenEnabled

/** Hides everything around the page. Browsers allow it only right after a click. */
export function fillDisplay() {
  if (canFillDisplay) document.documentElement.requestFullscreen({ navigationUI: 'hide' }).catch(() => {})
}

export function leaveDisplay() {
  if (document.fullscreenElement) document.exitFullscreen().catch(() => {})
}

const watchDisplay = (update: () => void) => {
  document.addEventListener('fullscreenchange', update)
  return () => document.removeEventListener('fullscreenchange', update)
}

export const useDisplayFilled = () => useSyncExternalStore(watchDisplay, () => document.fullscreenElement !== null)

/** Keeps the display on while the component is shown. Returns false when the browser does not allow it. */
export function useAwake() {
  const [allowed, setAllowed] = useState(true)

  useEffect(() => {
    let lock: WakeLockSentinel | null = null
    let active = true
    // Browsers end it whenever the page is hidden, so it is asked for again.
    const stayOn = async () => {
      if (document.visibilityState !== 'visible' || lock?.released === false) return
      try {
        // Only available at https addresses.
        const next = await navigator.wakeLock.request('screen')
        if (!active) return void next.release()
        lock = next
        setAllowed(true)
      } catch {
        if (active) setAllowed(false)
      }
    }
    stayOn()
    document.addEventListener('visibilitychange', stayOn)
    return () => {
      active = false
      document.removeEventListener('visibilitychange', stayOn)
      lock?.release()
    }
  }, [])

  return allowed
}

const SIGNS_OF_LIFE = ['pointermove', 'pointerdown', 'keydown'] as const

/** Buttons and the pointer disappear after this time on a display on the wall. */
const IDLE_SECONDS = 6

/** Turns true when nobody has touched anything for a while. */
export function useIdle(wanted: boolean) {
  const [idle, setIdle] = useState(false)

  useEffect(() => {
    if (!wanted) return
    let timer = 0
    const wake = () => {
      setIdle(false)
      clearTimeout(timer)
      timer = window.setTimeout(() => setIdle(true), IDLE_SECONDS * 1000)
    }
    wake()
    for (const event of SIGNS_OF_LIFE) window.addEventListener(event, wake)
    return () => {
      clearTimeout(timer)
      for (const event of SIGNS_OF_LIFE) window.removeEventListener(event, wake)
    }
  }, [wanted])

  return wanted && idle
}
