import { useEffect, useState } from 'react'

const TYPING_MS = 250

/** Follows what somebody types with a short delay. */
export function useSettled(value: string) {
  const [settled, setSettled] = useState(value)
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), TYPING_MS)
    return () => clearTimeout(timer)
  }, [value])
  return settled
}
