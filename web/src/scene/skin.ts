import { createContext, useContext } from 'react'
import { AdditiveBlending, Color, MeshPhysicalMaterial, MeshStandardMaterial, NormalBlending, Vector2 } from 'three'
import type { Blending, Material, MeshStandardMaterialParameters } from 'three'
import type { Health } from '../data/types'
import type { Theme } from '../state/app'
import type { Surfaces } from './surfaces'

export type MaterialName =
  | 'paint' | 'case' | 'grille' | 'mesh' | 'trim' | 'steel' | 'fin' | 'plastic' | 'rubber' | 'cavity' | 'board'
  | 'chip' | 'gold' | 'accent' | 'print' | 'clip' | 'jacket' | 'screen' | 'smoke' | 'glass'

type Finish = [color: string, metalness: number, roughness: number]

export interface Skin {
  theme: Theme
  heat: boolean
  materials: Record<MaterialName, Material>
  /** The same surfaces for parts that are tinted by their temperature in the heat view. */
  thermal: Record<MaterialName, Material>
  /** Brightness of light sources. Kept close to 1 so tone mapping preserves their hue. */
  glow: number
  signal: Record<Health | 'accent' | 'off', Color>
  blending: Blending
}

type Finishes = Record<Exclude<MaterialName, 'smoke' | 'glass'>, Finish>

const FINISHES: Record<Theme, Finishes> = {
  dark: {
    paint: ['#35373c', 0.55, 0.38],
    case: ['#9a9da3', 0.65, 0.38],
    grille: ['#3f4146', 0.55, 0.38],
    mesh: ['#1f2023', 0.3, 0.5],
    trim: ['#4c4e54', 1, 0.36],
    steel: ['#b4b7bc', 1, 0.3],
    fin: ['#d2d5da', 1, 0.24],
    plastic: ['#161618', 0, 0.42],
    rubber: ['#0d0d0e', 0, 0.85],
    cavity: ['#020202', 0, 0.95],
    board: ['#123029', 0.2, 0.5],
    chip: ['#17171a', 0.2, 0.38],
    gold: ['#c9974a', 1, 0.3],
    accent: ['#c24400', 0, 0.38],
    print: ['#8f9093', 0, 0.6],
    clip: ['#8d9299', 0, 0.2],
    jacket: ['#b84000', 0, 0.42],
    screen: ['#040405', 0, 0.1],
  },
  light: {
    paint: ['#d9d8d4', 0, 0.36],
    case: ['#c3c6ca', 0.85, 0.36],
    grille: ['#d9d8d4', 0, 0.4],
    mesh: ['#232427', 0.2, 0.5],
    trim: ['#8b8e94', 1, 0.34],
    steel: ['#c4c7cb', 1, 0.28],
    fin: ['#dcdfe3', 1, 0.24],
    plastic: ['#1d1d20', 0, 0.42],
    rubber: ['#2a2a2c', 0, 0.85],
    cavity: ['#0c0c0d', 0, 0.95],
    board: ['#1f4a42', 0.15, 0.5],
    chip: ['#26272a', 0.15, 0.4],
    gold: ['#c9974a', 1, 0.3],
    accent: ['#dc5000', 0, 0.38],
    print: ['#4b4c50', 0, 0.6],
    clip: ['#aeb3ba', 0, 0.2],
    jacket: ['#d44c00', 0, 0.42],
    screen: ['#050506', 0, 0.1],
  },
}

/** Cold metal without any colour of its own, so that only the temperatures stand out in the heat view. */
const COLD: Finishes = {
  ...FINISHES.dark,
  paint: ['#363a43', 0.6, 0.36],
  case: ['#6a6e78', 0.65, 0.4],
  grille: ['#40444e', 0.6, 0.36],
  mesh: ['#1a1b1f', 0.3, 0.5],
  trim: ['#474a51', 1, 0.36],
  steel: ['#7d8189', 1, 0.32],
  fin: ['#7d8189', 1, 0.3],
  board: ['#15171a', 0.2, 0.5],
  gold: ['#5d616c', 1, 0.3],
  accent: ['#2a2d35', 0, 0.4],
  print: ['#5d616c', 0, 0.6],
  clip: ['#3d414b', 0, 0.3],
  jacket: ['#1a1c22', 0, 0.42],
}

/** Parts that show no temperature even on a warm device. */
const STAYS_COLD: MaterialName[] = ['cavity', 'rubber', 'print', 'trim']

/** How strongly a warm part shows its colour, and how much light it gives off itself. */
const THERMAL = { face: 0.6, frame: 0.16, glow: 0.95 }

/** Distance between the holes of perforated metal, and the holes that its picture shows. */
export const HOLES = { grille: 0.098, mesh: 0.052, across: 4, up: 2 * Math.sqrt(3) }

/** Average brightness of the pictures that vary the roughness. The set roughness is reached with it. */
const SMUDGES = 0.5
const BRUSHED = 0.62

/** Grain, brush lines and holes of the materials that have them. In bright light the brush lines only show in the reflections. */
function textured(name: MaterialName, roughness: number, surface: Surfaces, bright = false): MeshStandardMaterialParameters {
  if (name === 'paint' || name === 'plastic') {
    return {
      normalMap: surface('coat-normal', 1.6),
      normalScale: new Vector2(0.5, 0.5),
      roughnessMap: surface('smudges', 0.17),
      roughness: roughness / SMUDGES,
    }
  }
  if (name === 'case' || name === 'trim') {
    const brushed = surface('brushed', 0.42)
    return { map: bright ? null : brushed, roughnessMap: brushed, roughness: roughness / BRUSHED, bumpMap: brushed, bumpScale: bright ? 0.35 : 0.6 }
  }
  if (name === 'steel') return { roughnessMap: surface('brushed', 0.8), roughness: roughness / BRUSHED }
  if (name === 'grille' || name === 'mesh') {
    const repeat = [1 / (HOLES[name] * HOLES.across), 1 / (HOLES[name] * HOLES.up)] as const
    return { map: surface('holes', ...repeat), normalMap: surface('holes-normal', ...repeat) }
  }
  return {}
}

/** Takes the colour from the temperature and keeps the surface, so the part still looks like itself. */
function createThermal(name: MaterialName, surface: Surfaces) {
  const roughness = 0.5
  const color = new Color().setScalar(name === 'plastic' ? THERMAL.frame : THERMAL.face)
  const material = new MeshStandardMaterial({ color, metalness: 0, roughness, ...textured(name, roughness, surface) })
  material.onBeforeCompile = (shader) => {
    shader.fragmentShader = shader.fragmentShader.replace(
      '#include <emissivemap_fragment>',
      `#include <emissivemap_fragment>\ntotalEmissiveRadiance += diffuseColor.rgb * ${THERMAL.glow.toFixed(2)};`,
    )
  }
  return material
}

function createSkin(theme: Theme, heat: boolean, surface: Surfaces): Skin {
  const materials = {} as Record<MaterialName, Material>
  const thermal = {} as Record<MaterialName, Material>
  for (const [key, [color, metalness, roughness]] of Object.entries(heat ? COLD : FINISHES[theme])) {
    const name = key as MaterialName
    materials[name] = new MeshStandardMaterial({ color, metalness, roughness, ...textured(name, roughness, surface, theme === 'light' && !heat) })
    thermal[name] = heat && !STAYS_COLD.includes(name) ? createThermal(name, surface) : materials[name]
  }
  materials.smoke = new MeshStandardMaterial({
    color: heat || theme === 'dark' ? '#50545c' : '#8d929a',
    metalness: 0,
    roughness: 0.18,
    transparent: true,
    opacity: 0.24,
    depthWrite: false,
  })
  materials.glass = new MeshPhysicalMaterial({
    color: theme === 'dark' ? '#9fb0c0' : '#ffffff',
    metalness: 0,
    roughness: 0.06,
    transparent: true,
    opacity: 0.07,
    depthWrite: false,
  })

  for (const [name, material] of [...Object.entries(thermal), ...Object.entries(materials)]) material.name = name

  const dark = theme === 'dark'
  return {
    theme,
    heat,
    materials,
    thermal,
    glow: dark ? 1.2 : 1,
    signal: {
      ok: new Color(dark ? '#35e08e' : '#12934f'),
      warning: new Color(dark ? '#ffb020' : '#d98200'),
      failed: new Color(dark ? '#ff3b30' : '#d3221a'),
      unknown: new Color(dark ? '#a9b4c2' : '#5f6b7a'),
      accent: new Color('#ff5f00'),
      off: new Color(dark ? '#1d1d20' : '#8c8c90'),
    },
    blending: dark ? AdditiveBlending : NormalBlending,
  }
}

/** Name of the group with everything in the rack. */
export const RACK = 'rack'

const skins = new Map<string, Skin>()

/** Keeps each skin, because the shaders of its materials take long to prepare. */
export function skinFor(theme: Theme, heat: boolean, surface: Surfaces) {
  const key = `${theme} ${heat}`
  const skin = skins.get(key) ?? createSkin(theme, heat, surface)
  skins.set(key, skin)
  return skin
}

export const SkinContext = createContext<Skin | null>(null)

export function useSkin() {
  const skin = useContext(SkinContext)
  if (!skin) throw new Error('useSkin must be used inside the scene')
  return skin
}

const HEAT_STOPS: [temperature: number, color: Color][] = [
  [20, new Color('#1b1a6b')],
  [35, new Color('#6a1fb0')],
  [48, new Color('#d8336a')],
  [62, new Color('#ff7a1a')],
  [85, new Color('#fff2a8')],
]

/** Where nothing measures the temperature. */
const UNMEASURED = new Color('#24252e')

export function heatColor(temperature: number | null, target: Color) {
  if (temperature === null) return target.copy(UNMEASURED)
  const last = HEAT_STOPS.length - 1
  if (temperature <= HEAT_STOPS[0][0]) return target.copy(HEAT_STOPS[0][1])
  for (let index = 0; index < last; index++) {
    const [low, from] = HEAT_STOPS[index]
    const [high, to] = HEAT_STOPS[index + 1]
    if (temperature <= high) return target.lerpColors(from, to, (temperature - low) / (high - low))
  }
  return target.copy(HEAT_STOPS[last][1])
}
