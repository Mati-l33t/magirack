import { useGLTF } from '@react-three/drei'
import { useMemo } from 'react'
import { Mesh } from 'three'
import type { BufferGeometry, Material } from 'three'
import type { MaterialName } from './skin'

export interface Piece {
  geometry: BufferGeometry
  material: MaterialName
}

const FILES = [
  'server', 'nas', 'firewall', 'switch', 'ups', 'drive-small', 'drive-large',
  'fan', 'heatsink', 'dimm', 'rack', 'blank', 'console', 'plug', 'power', 'nameplate',
] as const

export type PartFile = (typeof FILES)[number]

const path = (file: PartFile) => `${import.meta.env.BASE_URL}models/${file}.glb`

for (const file of FILES) useGLTF.preload(path(file), false, false)

/** Geometry of one model file, grouped by the object names used when authoring it. */
export function usePart(file: PartFile): Record<string, Piece[]> {
  const { scene } = useGLTF(path(file), false, false)
  return useMemo(() => {
    const groups: Record<string, Piece[]> = {}
    for (const object of scene.children) {
      const pieces: Piece[] = []
      object.traverse((child) => {
        if (child instanceof Mesh) {
          pieces.push({ geometry: child.geometry, material: (child.material as Material).name as MaterialName })
        }
      })
      groups[object.name] = pieces
    }
    return groups
  }, [scene])
}

export type Position = [x: number, y: number, z: number]
