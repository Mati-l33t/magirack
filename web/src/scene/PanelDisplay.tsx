import { useFrame } from '@react-three/fiber'
import { useEffect, useMemo, useRef } from 'react'
import { CanvasTexture, Mesh, MeshBasicMaterial, SRGBColorSpace } from 'three'
import type { Telemetry } from '../data/types'
import { useTelemetry } from '../state/telemetry'
import type { DrawDisplay } from './displayPictures'
import type { Position } from './parts'
import { powerAt } from './power'
import { useSkin } from './skin'

const PIXELS_PER_DECIMETRE = 560
const AMBER = '#ff8a3c'

interface PanelDisplayProps {
  position: Position
  size: [width: number, height: number]
  /** Called again with every new sample. */
  draw: DrawDisplay
}

function createDisplay(width: number, height: number) {
  const canvas = document.createElement('canvas')
  canvas.width = Math.round(width * PIXELS_PER_DECIMETRE)
  canvas.height = Math.round(height * PIXELS_PER_DECIMETRE)
  const texture = new CanvasTexture(canvas)
  texture.colorSpace = SRGBColorSpace
  texture.anisotropy = 8
  const context = canvas.getContext('2d')
  const paint = (draw: DrawDisplay, history: Telemetry[]) => {
    if (!context) return
    context.fillStyle = '#050506'
    context.fillRect(0, 0, canvas.width, canvas.height)
    context.fillStyle = AMBER
    draw(context, canvas.width, canvas.height, history)
    texture.needsUpdate = true
  }
  return { texture, material: new MeshBasicMaterial({ map: texture, toneMapped: false }), paint }
}

/** Small display on the front of a device. */
export function PanelDisplay({ position, size: [width, height], draw }: PanelDisplayProps) {
  const { heat } = useSkin()
  const { texture, material, paint } = useMemo(() => createDisplay(width, height), [width, height])
  const surface = useRef<Mesh>(null)

  useEffect(() => {
    paint(draw, useTelemetry.getState().history)
    return useTelemetry.subscribe((state, previous) => state.history !== previous.history && paint(draw, state.history))
  }, [paint, draw])
  useEffect(() => () => {
    texture.dispose()
    material.dispose()
  }, [texture, material])

  useFrame(() => {
    if (surface.current) material.color.setScalar(heat ? 0 : powerAt(surface.current.matrixWorld.elements[13]))
  })

  return (
    <mesh ref={surface} position={position} material={material} raycast={() => null}>
      <planeGeometry args={[width, height]} />
    </mesh>
  )
}
