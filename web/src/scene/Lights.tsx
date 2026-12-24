import { useFrame } from '@react-three/fiber'
import { useLayoutEffect, useMemo, useRef } from 'react'
import { Color, InstancedMesh, Matrix4 } from 'three'
import type { Telemetry } from '../data/types'
import { useTelemetry } from '../state/telemetry'
import type { Position } from './parts'
import { powerAt } from './power'
import { useSkin } from './skin'
import type { Skin } from './skin'

/** Colour of a light while the rack is in standby. */
export type StandbyRule = (index: number, skin: Skin, target: Color) => void

export type LightRule = (telemetry: Telemetry, index: number, time: number, skin: Skin, target: Color) => void

interface LightsProps {
  positions: Position[]
  size: [width: number, height: number, depth: number]
  rule: LightRule
  standby?: StandbyRule
}

const dark: StandbyRule = (_index, { signal }, target) => void target.copy(signal.off)

/** A set of small indicator lights whose colours follow the telemetry. */
export function Lights({ positions, size, rule, standby = dark }: LightsProps) {
  const skin = useSkin()
  const mesh = useRef<InstancedMesh>(null)

  useLayoutEffect(() => {
    if (!mesh.current) return
    const matrix = new Matrix4()
    positions.forEach((position, index) => mesh.current?.setMatrixAt(index, matrix.makeTranslation(...position)))
    mesh.current.instanceMatrix.needsUpdate = true
    mesh.current.computeBoundingSphere()
  }, [positions])

  const color = useRef(new Color())
  const idle = useRef(new Color())
  useFrame(({ clock }) => {
    if (!mesh.current) return
    const { current } = useTelemetry.getState()
    const level = powerAt(mesh.current.matrixWorld.elements[13])
    for (let index = 0; index < positions.length; index++) {
      rule(current, index, clock.elapsedTime, skin, color.current)
      if (level < 1) {
        standby(index, skin, idle.current)
        color.current.lerpColors(idle.current, color.current, level)
      }
      mesh.current.setColorAt(index, color.current)
    }
    if (mesh.current.instanceColor) mesh.current.instanceColor.needsUpdate = true
  })

  return (
    <instancedMesh key={positions.length} ref={mesh} args={[undefined, undefined, positions.length]} raycast={() => null}>
      <boxGeometry args={size} />
      <meshBasicMaterial toneMapped={false} />
    </instancedMesh>
  )
}

interface BackLightsProps {
  spec: { depth: number; rear: { network: number[]; power: number[][] } }
  runs: (telemetry: Telemetry) => boolean
}

/** Lights on the back of a device: one for each power supply, and two at the network socket. */
export function BackLights({ spec: { depth, rear }, runs }: BackLightsProps) {
  const { heat } = useSkin()
  const positions = useMemo((): Position[] => {
    const [x, y] = rear.network
    return [
      ...rear.power.map(([, height]): Position => [1.68, height + 0.145, -depth - 0.037]),
      ...[0.045, -0.045].map((side): Position => [x + side, y + 0.082, -depth - 0.012]),
    ]
  }, [depth, rear])
  const rule = useMemo((): LightRule => {
    const supplies = rear.power.length
    return (telemetry, index, time, { signal, glow }, target) => {
      if (!runs(telemetry)) return void target.copy(signal.off)
      const busy = index === supplies && Math.sin(time * 19) * Math.sin(time * 7.3) > 0.2
      target.copy(index === supplies ? signal.accent : signal.ok).multiplyScalar(busy ? glow * 0.2 : glow)
    }
  }, [rear, runs])
  return !heat && <Lights positions={positions} size={[0.026, 0.02, 0.01]} rule={rule} />
}
