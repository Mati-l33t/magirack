import { useFrame } from '@react-three/fiber'

/** Seconds until the shadows are drawn again although nothing told about a movement. */
const REST = 1

let moved = true
let drawn = 0

/** To be called when something in the rack changes its place. */
export function moveShadows() {
  moved = true
}

/** Draws the shadows only when something moved. The rack mostly stands still, and drawing them costs a phone a lot. */
export function Shadows() {
  useFrame(({ gl }) => {
    const now = performance.now() / 1000
    gl.shadowMap.autoUpdate = false
    if (!moved && now - drawn < REST) return
    gl.shadowMap.needsUpdate = true
    drawn = now
    moved = false
  })
  return null
}
