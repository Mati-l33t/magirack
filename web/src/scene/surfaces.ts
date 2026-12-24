import { useTexture } from '@react-three/drei'
import { useMemo } from 'react'
import { RepeatWrapping, SRGBColorSpace } from 'three'
import type { Texture } from 'three'

const NAMES = [
  'coat-normal', 'smudges', 'brushed', 'holes', 'holes-normal',
  'concrete', 'tiles', 'tiles-rough', 'polished', 'polished-rough', 'plaster', 'window',
] as const

export type SurfaceName = (typeof NAMES)[number]

const COLORS: SurfaceName[] = ['brushed', 'holes', 'concrete', 'tiles', 'polished', 'plaster']
const paths = NAMES.map((name) => `${import.meta.env.BASE_URL}textures/${name}.webp`)

useTexture.preload(paths)

/** Gives a texture that repeats so many times in a decimetre, or across the whole face of a plain shape. */
export type Surfaces = (name: SurfaceName, repeat: number, upwards?: number) => Texture

/** Seamless pictures of the materials. The shapes have texture coordinates in decimetres. */
export function useSurfaces(): Surfaces {
  const loaded = useTexture(paths)
  return useMemo(
    () => (name, repeat, upwards = repeat) => {
      const texture = loaded[NAMES.indexOf(name)].clone()
      texture.wrapS = texture.wrapT = RepeatWrapping
      texture.repeat.set(repeat, upwards)
      texture.anisotropy = 8
      if (COLORS.includes(name)) texture.colorSpace = SRGBColorSpace
      texture.needsUpdate = true
      return texture
    },
    [loaded],
  )
}
