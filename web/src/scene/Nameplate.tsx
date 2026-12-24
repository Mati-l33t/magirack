import { useFrame } from '@react-three/fiber'
import { useMemo } from 'react'
import { MeshBasicMaterial, MeshStandardMaterial } from 'three'
import { lightsProgress } from '../state/themeChange'
import { STRIPS } from './daylight'
import layout from './layout.json'
import { usePart } from './parts'
import type { Position } from './parts'
import { PartMesh } from './PartMesh'
import { climbed } from './power'
import { useSkin } from './skin'

/** On the lowest unit when nothing is in it, otherwise smaller on the frame below. */
const PLACES = {
  panel: { position: [0, layout.rackUnit / 2, 0.026] as Position, scale: 1 },
  frame: { position: [0, -0.15, 0.044] as Position, scale: 0.78 },
}
/** Enamel of the letters. At night they shine a little, so that they can be read before the lamps are on. */
const LETTERS = { dark: { color: '#a3a5aa', shine: 0.07 }, light: { color: '#26272b', shine: 0 } }
/** Brightness of the bars without power. */
const STANDBY = 0.14

/** Name of the rack. The orange bars of its logo light up when the rack starts. */
export function Nameplate({ place }: { place: keyof typeof PLACES }) {
  const { plate, letters, bars } = usePart('nameplate')
  const { theme, heat, glow, signal, materials } = useSkin()
  const enamel = useMemo(() => {
    const { color, shine } = LETTERS[theme]
    return new MeshStandardMaterial({ color, roughness: 0.32, metalness: 0, emissive: color, emissiveIntensity: shine })
  }, [theme])
  const lit = useMemo(() => new MeshBasicMaterial({ toneMapped: false }), [])

  useFrame(() => {
    const level = Math.min(climbed(), theme === 'dark' ? STRIPS(lightsProgress()) : 1)
    lit.color.copy(signal.off).lerp(signal.accent, STANDBY + (1 - STANDBY) * level)
    if (theme === 'dark') lit.color.multiplyScalar(glow * 0.9)
  })

  return (
    <group {...PLACES[place]}>
      <PartMesh pieces={plate} />
      {letters.map(({ geometry }) => (
        <mesh key={geometry.uuid} geometry={geometry} material={heat ? materials.print : enamel} castShadow receiveShadow raycast={() => null} />
      ))}
      {bars.map(({ geometry }) => (
        <mesh key={geometry.uuid} geometry={geometry} material={heat ? materials.accent : lit} raycast={() => null} />
      ))}
    </group>
  )
}
