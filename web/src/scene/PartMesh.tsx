import { useFrame } from '@react-three/fiber'
import { useLayoutEffect, useRef } from 'react'
import type { ReactNode } from 'react'
import { Color, Group, InstancedMesh, Matrix4 } from 'three'
import type { Telemetry } from '../data/types'
import { useTelemetry } from '../state/telemetry'
import type { Piece, Position } from './parts'
import { heatColor, useSkin } from './skin'
import type { MaterialName } from './skin'

const ignoreRaycast = () => null
/** Clear materials, and those that only lie flat on or inside of others. */
const SHADOWLESS = new Set<MaterialName>(['glass', 'smoke', 'cavity', 'print', 'gold', 'screen', 'accent'])
const hasShadow = ({ material }: Piece) => !SHADOWLESS.has(material)

export function PartMesh({ pieces }: { pieces: Piece[] }) {
  const { materials } = useSkin()
  return pieces.map((piece) => (
    <mesh
      key={piece.geometry.uuid}
      geometry={piece.geometry}
      material={materials[piece.material]}
      castShadow={hasShadow(piece)}
      receiveShadow
      raycast={ignoreRaycast}
    />
  ))
}

/** The back of a device. It is only drawn for a viewer who is behind it, which leaves more time for the front. */
export function BackPanel({ pieces, depth, children }: { pieces: Piece[]; depth: number; children?: ReactNode }) {
  const panel = useRef<Group>(null)
  useFrame(({ camera }) => {
    if (panel.current) panel.current.visible = camera.position.z < -depth
  })
  return (
    <group ref={panel} visible={false}>
      <PartMesh pieces={pieces} />
      {children}
    </group>
  )
}

interface InstancedPartProps {
  pieces: Piece[]
  positions: Position[]
  /** Surface temperature per instance, used by the heat view. */
  temperature?: (telemetry: Telemetry, index: number) => number | null
}

export function InstancedPart({ pieces, positions, temperature }: InstancedPartProps) {
  const { materials, thermal, heat } = useSkin()
  const meshes = useRef<(InstancedMesh | null)[]>([])

  useLayoutEffect(() => {
    const matrix = new Matrix4()
    for (const mesh of meshes.current) {
      if (!mesh) continue
      positions.forEach((position, index) => mesh.setMatrixAt(index, matrix.makeTranslation(...position)))
      mesh.instanceMatrix.needsUpdate = true
      mesh.computeBoundingSphere()
    }
  }, [pieces, positions])

  useLayoutEffect(() => {
    if (!temperature) return
    const color = new Color()
    const paint = (telemetry: Telemetry) => {
      for (const mesh of meshes.current) {
        if (!mesh) continue
        for (let index = 0; index < positions.length; index++) {
          if (heat) heatColor(temperature(telemetry, index), color)
          else color.setScalar(1)
          mesh.setColorAt(index, color)
        }
        if (mesh.instanceColor) mesh.instanceColor.needsUpdate = true
      }
    }
    paint(useTelemetry.getState().current)
    return heat ? useTelemetry.subscribe(({ current }) => paint(current)) : undefined
  }, [heat, pieces, positions, temperature])

  return pieces.map((piece, index) => (
    <instancedMesh
      key={`${piece.geometry.uuid}-${positions.length}`}
      ref={(mesh) => {
        meshes.current[index] = mesh
      }}
      // The material is left out here: a changed argument would recreate the mesh and drop its transforms.
      args={[piece.geometry, undefined, positions.length]}
      material={(temperature ? thermal : materials)[piece.material]}
      castShadow={hasShadow(piece)}
      receiveShadow
      raycast={ignoreRaycast}
    />
  ))
}
