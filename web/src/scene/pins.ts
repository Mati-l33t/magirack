import { useFrame } from '@react-three/fiber'
import { useCallback } from 'react'
import { Vector3 } from 'three'
import { powerAt } from './power'

/** Seen from further back than this, the front of the rack is hidden. */
const FRONT = 1
const POWERED = 0.6

/** Elements of the page and the place in the rack that each of them follows. */
const pins = new Map<HTMLElement, Vector3>()
const point = new Vector3()

/** Ties an element to a place in the rack. */
export function usePin(x: number, y: number, z: number) {
  return useCallback(
    (element: HTMLElement | null) => {
      if (!element) return
      pins.set(element, new Vector3(x, y, z))
      return () => void pins.delete(element)
    },
    [x, y, z],
  )
}

/** Moves the elements along with the rack. They show as soon as the power has reached their place. */
export function Pins() {
  useFrame(({ camera, size }) => {
    camera.updateMatrixWorld()
    for (const [element, place] of pins) {
      point.copy(place).project(camera)
      const x = ((point.x + 1) / 2) * size.width
      const y = ((1 - point.y) / 2) * size.height
      element.style.translate = `${x.toFixed(1)}px ${y.toFixed(1)}px`
      element.dataset.shown = String(powerAt(place.y) > POWERED && camera.position.z > FRONT)
    }
  })
  return null
}
