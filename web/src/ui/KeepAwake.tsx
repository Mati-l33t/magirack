import { useEffect, useState } from 'react'
import { useAwake } from '../state/display'

const HINT_SECONDS = 15

/** Keeps the display on, or tells once that it may go dark. */
export function KeepAwake() {
  const awake = useAwake()
  const [hinted, setHinted] = useState(false)
  useEffect(() => {
    const timer = setTimeout(() => setHinted(true), HINT_SECONDS * 1000)
    return () => clearTimeout(timer)
  }, [])
  if (awake || hinted) return null
  return (
    <p className="awake-hint" role="status">
      {window.isSecureContext
        ? 'This browser may let the display turn off. You can change that in the settings of the device.'
        : 'The display may turn off by itself. MagiRack can keep it on when you open it at an https address.'}
    </p>
  )
}
