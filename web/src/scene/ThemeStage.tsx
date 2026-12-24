import { createPortal, useFrame, useThree } from '@react-three/fiber'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Color, Group, InstancedMesh, Light, Material, Mesh, Scene, ShaderMaterial, Texture } from 'three'
import type { Object3D, WebGLRenderer } from 'three'
import { useApp } from '../state/app'
import type { Theme } from '../state/app'
import { joinThemeChange, useThemeChange } from '../state/themeChange'
import { compileFor, shadersReady } from './shaders'
import { moveShadows } from './shadows'
import { RACK, SkinContext, skinFor } from './skin'
import type { MaterialName, Skin } from './skin'
import { Studio } from './Studio'
import { useSurfaces } from './surfaces'

/** Time without a change after which the other theme is prepared, so that the button answers at once. */
const REST_MS = 6000
/** Pictures that the reflections of the other room need. */
const SETTLING_FRAMES = 2

/** The settings fill the whole window of a phone, as in settings.css. */
const narrow = window.matchMedia('(width < 640px)')

const WHITE = new Color('#ffffff')

const twins = new Map<string, Material>()

/** Lights, cables and screens get a new material with every theme. A copy that stays keeps their shaders. */
function twinOf(material: Material) {
  const shader = material instanceof ShaderMaterial ? material.fragmentShader : material.customProgramCacheKey()
  const kind = [material.type, 'map' in material && material.map !== null, material.side, material.toneMapped, shader].join()
  let twin = twins.get(kind)
  if (!twin) {
    twin = material.clone()
    twin.onBeforeCompile = material.onBeforeCompile
    twins.set(kind, twin)
  }
  return twin
}

/** One shape for each kind of surface in the rack, in the materials of another skin. */
function samplesOf(rack: Object3D | undefined, skin: Skin) {
  const samples = new Group()
  const kinds = new Set<string>()
  rack?.traverse((object) => {
    if (!(object instanceof Mesh) || !(object.material instanceof Material)) return
    const instanced = object instanceof InstancedMesh
    const tinted = instanced && object.instanceColor !== null
    const name = object.material.name as MaterialName
    const material = name in skin.materials ? (tinted ? skin.thermal : skin.materials)[name] : twinOf(object.material)
    const kind = [material.uuid, instanced, tinted, object.receiveShadow, ...Object.keys(object.geometry.attributes)].join()
    if (kinds.has(kind)) return
    kinds.add(kind)
    const sample = instanced ? new InstancedMesh(object.geometry, material, 1) : new Mesh(object.geometry, material)
    if (tinted && sample instanceof InstancedMesh) sample.setColorAt(0, WHITE)
    sample.receiveShadow = object.receiveShadow
    samples.add(sample)
  })
  // They are prepared, but never drawn.
  samples.visible = false
  return samples
}

/** The lamps inside of the rack. A shader only fits a room with the same number of lamps. */
function lampsOf(rack: Object3D | undefined) {
  const lamps = new Group()
  rack?.traverseVisible((object) => {
    if (object instanceof Light) lamps.add(object.clone())
  })
  return lamps
}

/** Sends the pictures of the materials to the graphics card. */
function loadTextures(gl: WebGLRenderer, scene: Scene) {
  scene.traverse((object) => {
    if (!(object instanceof Mesh) || !(object.material instanceof Material)) return
    for (const value of Object.values(object.material)) {
      if (value instanceof Texture && !value.isRenderTargetTexture && value.image) gl.initTexture(value)
    }
  })
}

interface Rehearsal {
  theme: Theme
  onReady: () => void
}

/** The room in the other theme, out of sight, with samples of everything in the rack. */
function Backstage({ rehearsal: { theme, onReady }, detailed }: { rehearsal: Rehearsal; detailed: boolean }) {
  const { gl, scene, camera } = useThree()
  const heat = useApp((state) => state.heat)
  const surfaces = useSurfaces()
  const skin = skinFor(theme, heat, surfaces)
  const stage = useMemo(() => new Scene(), [])
  const frames = useRef(0)

  useFrame(() => {
    frames.current += 1
    if (frames.current <= SETTLING_FRAMES) return
    if (frames.current === SETTLING_FRAMES + 1) {
      const rack = scene.getObjectByName(RACK)
      const visitors = [samplesOf(rack, skin), lampsOf(rack)]
      stage.add(...visitors)
      compileFor(gl, stage, camera)
      loadTextures(gl, stage)
      stage.remove(...visitors)
      // The lights of this room must not leave their shadows in the other one.
      moveShadows()
    } else if (shadersReady(gl)) onReady()
  })

  return createPortal(
    <SkinContext value={skin}>
      <Studio theme={theme} detailed={detailed} />
    </SkinContext>,
    stage,
  )
}

interface ThemeStageProps {
  theme: Theme
  detailed: boolean
  /** Something covers the scene, so it draws no pictures. */
  resting: boolean
}

/** Lets the rack take part in a change of the theme: prepares the next one, and draws it before the page shows it. */
export function ThemeStage({ theme, detailed, resting }: ThemeStageProps) {
  const { gl, advance } = useThree()
  const [rehearsal, setRehearsal] = useState<Rehearsal | null>(null)
  const changing = useThemeChange((state) => state.next !== null)
  const drawn = useRef<(() => void) | null>(null)
  const prepare = useCallback((next: Theme) => new Promise<void>((onReady) => setRehearsal({ theme: next, onReady })), [])
  const leave = useCallback(() => setRehearsal(null), [])

  useEffect(() => {
    drawn.current?.()
    drawn.current = null
  }, [theme])

  useEffect(
    () =>
      joinThemeChange({
        prepare,
        draw: () =>
          new Promise((resolve) => {
            drawn.current = () => {
              // The browser asks for no pictures while it keeps the old one.
              advance(performance.now())
              const context = gl.getContext()
              // Reading a pixel waits until the picture is finished.
              context.readPixels(0, 0, 1, 1, context.RGBA, context.UNSIGNED_BYTE, new Uint8Array(4))
              resolve()
            }
          }),
        isSeen: () => !narrow.matches || useApp.getState().settings === null,
        leave,
      }),
    [gl, advance, prepare, leave],
  )

  useEffect(() => {
    if (changing || resting) return
    const timer = setTimeout(() => void prepare(theme === 'dark' ? 'light' : 'dark').then(leave), REST_MS)
    return () => clearTimeout(timer)
  }, [changing, resting, theme, detailed, prepare, leave])

  return rehearsal && <Backstage key={rehearsal.theme} rehearsal={rehearsal} detailed={detailed} />
}
