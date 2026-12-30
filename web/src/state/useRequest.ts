import { useEffect, useState } from 'react'

interface RequestState<T> {
  key: string
  data: T | null
  error: string | null
}

/** Numbers requests. An answer counts only while nothing newer has arrived, because a slow one can come late. */
export function inOrder() {
  let asked = 0
  let arrived = 0
  return () => {
    const mine = ++asked
    return () => {
      if (mine < arrived) return false
      arrived = mine
      return true
    }
  }
}

/**
 * Loads data for a key, and again every `refresh` seconds. Data of an earlier key is never shown.
 * A hidden tab does not load anything and catches up as soon as it is visible again.
 */
export function useRequest<T>(key: string, load: () => Promise<T>, refresh?: number) {
  const [state, setState] = useState<RequestState<T>>({ key, data: null, error: null })

  useEffect(() => {
    let active = true
    const next = inOrder()
    const run = () => {
      const isNews = next()
      load().then(
        (data) => active && isNews() && setState({ key, data, error: null }),
        ({ message }: Error) => active && isNews() && setState((last) => ({ key, data: last.key === key ? last.data : null, error: message })),
      )
    }
    const refreshVisible = () => {
      if (!document.hidden) run()
    }
    run()
    const timer = refresh ? setInterval(refreshVisible, refresh * 1000) : undefined
    if (refresh) document.addEventListener('visibilitychange', refreshVisible)
    return () => {
      active = false
      clearInterval(timer)
      document.removeEventListener('visibilitychange', refreshVisible)
    }
    // The key stands for everything the loader depends on.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, refresh])

  const fresh = state.key === key
  return { data: fresh ? state.data : null, error: fresh ? state.error : null }
}
