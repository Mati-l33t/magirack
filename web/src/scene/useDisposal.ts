import { useEffect } from 'react'
import type { BufferGeometry } from 'three'

/** Frees the memory of the graphics card when a drawn geometry is replaced or gone. */
export function useDisposal(geometry: BufferGeometry | null) {
  useEffect(() => () => geometry?.dispose(), [geometry])
}
