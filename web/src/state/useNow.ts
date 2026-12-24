import { useEffect, useState } from 'react'

const REFRESH_SECONDS = 5

/** Current time in seconds, often enough for a clock without seconds. */
export function useNow() {
  const [now, setNow] = useState(() => Date.now() / 1000)
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now() / 1000), REFRESH_SECONDS * 1000)
    return () => clearInterval(timer)
  }, [])
  return now
}
