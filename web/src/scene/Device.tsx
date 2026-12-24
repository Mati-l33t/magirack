import { useFrame } from '@react-three/fiber'
import { useEffect, useMemo, useRef } from 'react'
import type { ReactNode } from 'react'
import { Group, MathUtils } from 'three'
import { useApp } from '../state/app'
import type { DeviceId } from '../state/app'
import { prefersReducedMotion } from '../state/motion'
import { moveShadows } from './shadows'
import { useSkin } from './skin'
import { useSelection } from './useSelection'

interface DeviceProps {
  id: DeviceId
  y: number
  size: { width: number; height: number; depth: number }
  /** How far it comes forward while its page is open. */
  forward?: number
  children: ReactNode
}

const EDGE = 0.022
const SPEED = 4
/** Smaller movements cannot be seen. */
const STILL = 0.002

/** Lit frame around the front of the opened device. */
function SelectionEdge({ width, height }: { width: number; height: number }) {
  const { signal, glow, theme } = useSkin()
  const color = useMemo(() => signal.accent.clone().multiplyScalar(theme === 'dark' ? glow : 1), [signal, glow, theme])
  const bars: { position: [number, number]; size: [number, number] }[] = [
    { position: [0, 0], size: [width, EDGE] },
    { position: [0, height], size: [width, EDGE] },
    { position: [-width / 2, height / 2], size: [EDGE, height + EDGE] },
    { position: [width / 2, height / 2], size: [EDGE, height + EDGE] },
  ]
  return bars.map(({ position: [x, y], size }) => (
    <mesh key={`${x},${y}`} position={[x, y, 0.05]} raycast={() => null}>
      <boxGeometry args={[...size, 0.02]} />
      <meshBasicMaterial color={color} toneMapped={false} />
    </mesh>
  ))
}

/** Places a device in the rack and handles hovering and selection. */
export function Device({ id, y, size, forward = 0, children }: DeviceProps) {
  const hovered = useApp((state) => state.hovered === id)
  const setHovered = useApp((state) => state.setHovered)
  const { locked, inside, selected: opened } = useSelection()
  const select = useApp((state) => state.select)
  const selected = opened === id
  const highlighted = hovered && !selected && !locked
  const body = useRef<Group>(null)

  useFrame((_, delta) => {
    if (!body.current) return
    const target = selected && !inside ? forward : 0
    const { position } = body.current
    if (Math.abs(position.z - target) > STILL) moveShadows()
    position.z = prefersReducedMotion() ? target : MathUtils.damp(position.z, target, SPEED, Math.min(delta, 0.1))
  })

  useEffect(() => {
    if (!highlighted) return
    document.body.style.cursor = 'pointer'
    return () => {
      document.body.style.cursor = ''
    }
  }, [highlighted])

  return (
    <group ref={body} position-y={y}>
      {children}
      {!selected && !locked && (
        <mesh
          visible={false}
          position={[0, size.height / 2, -size.depth / 2]}
          onClick={(event) => {
            event.stopPropagation()
            setHovered(null)
            select(id)
          }}
          onPointerOver={(event) => {
            event.stopPropagation()
            setHovered(id)
          }}
          onPointerOut={() => setHovered(null)}
        >
          <boxGeometry args={[size.width + 0.4, size.height, size.depth + 0.1]} />
        </mesh>
      )}
      {selected && !inside && <SelectionEdge width={size.width + 0.5} height={size.height} />}
    </group>
  )
}
