import { useFrame, useThree } from '@react-three/fiber'
import { useEffect, useMemo, useRef, useState } from 'react'
import { Color, Group, MathUtils, Mesh, MeshBasicMaterial, PointLight, Vector3 } from 'three'
import type { Camera, Object3D } from 'three'
import { useApp } from '../state/app'
import { fitsConsole, useConsoleScreen, useOverviewNear } from '../state/consoleScreen'
import { prefersReducedMotion } from '../state/motion'
import { openBoard } from '../state/route'
import { isLocked, useSession } from '../state/session'
import { ConsolePicture } from './ConsolePicture'
import layout from './layout.json'
import { Lights } from './Lights'
import type { LightRule, StandbyRule } from './Lights'
import { usePart } from './parts'
import type { Position } from './parts'
import { BackPanel, PartMesh } from './PartMesh'
import { breath, power } from './power'
import { PICTURE } from './screenPicture'
import { isFacing, locateScreen, placePage } from './screenPage'
import { createScreenTexture } from './screenTexture'
import { moveShadows } from './shadows'
import { useSkin } from './skin'
import { useSelection } from './useSelection'

const { tray, keys, hinge, lid, screen, light } = layout.console
const FRONT = lid.thickness / 2
const SLIDE_SPEED = 2.6
/** Time in which the sign-in form moves onto the screen after the rack appeared. */
const ARRIVAL_SECONDS = 0.8
/** Brightness of the screen while the pointer is on it. */
const HOVERED = { dark: 1.35, light: 0.88 }
/** Width of the screen in the view, in pixels, from which on small text can be read. Between the two nothing changes. */
const READABLE = { from: 640, below: 560 }
/** Time after which the overview hides the picture below it, in seconds. */
const COVERED_SECONDS = 1
/** Sizes of the picture. One that is hardly larger than the screen in the view stays sharp. */
const SCALES = [0.25, 0.35, 0.5, 0.7, 1]
const SPARE = 1.15

const screenLight: Position[] = [[light[0], light[1], FRONT + 0.004]]
const lightRule: LightRule = (_telemetry, _index, _time, { signal, glow }, target) => void target.copy(signal.ok).multiplyScalar(glow)
const lightStandby: StandbyRule = (_index, { signal, glow }, target) => {
  target.copy(power.alarm > 0 ? signal.failed : signal.accent).multiplyScalar(glow)
}

/** Light below the keys. It flashes with every typed character and turns red after a wrong password. */
function KeyLight() {
  const { signal, theme } = useSkin()
  const material = useRef<MeshBasicMaterial>(null)
  const flash = useRef(0)
  const color = useMemo(() => new Color(), [])
  const typed = useSession((state) => state.typed)
  const locked = useSession(isLocked)

  useEffect(() => {
    if (typed > 0) flash.current = 1
  }, [typed])
  useFrame(({ clock }, delta) => {
    flash.current = MathUtils.damp(flash.current, 0, 7, Math.min(delta, 0.1))
    const base = theme === 'dark' ? 0.22 : 0.4
    const strength = base + (locked ? breath(clock.elapsedTime) * 0.12 : 0) + flash.current * 0.6
    color.copy(signal.accent).lerp(signal.failed, power.alarm).multiplyScalar(strength + power.alarm * 0.5)
    material.current?.color.copy(color)
  })

  return (
    <mesh position={[0, keys.z, keys.depth / 2 - keys.back]} rotation-x={-Math.PI / 2} raycast={() => null}>
      <planeGeometry args={[keys.width, keys.depth]} />
      <meshBasicMaterial ref={material} toneMapped={false} />
    </mesh>
  )
}

const corners = [new Vector3(), new Vector3()]

/** Width of the screen in the view, in pixels of the page, as if it was seen from the front. */
function widthInView(surface: Object3D, camera: Camera, size: { width: number; height: number }) {
  corners.forEach((corner, index) => surface.localToWorld(corner.set(0, (index - 0.5) * screen.height, 0)).project(camera))
  const [low, high] = corners
  return (Math.hypot(((high.x - low.x) * size.width) / 2, ((high.y - low.y) * size.height) / 2) * screen.width) / screen.height
}

function Screen() {
  const { signal, theme } = useSkin()
  const surface = useRef<Mesh>(null)
  const { material, paint, move, resize, settle } = useMemo(() => createScreenTexture(), [])
  const brightness = useRef(1)
  const arrived = useRef(prefersReducedMotion() ? 1 : 0)
  const [glance, setGlance] = useState(false)
  const overview = useOverviewNear()
  const covered = useRef(0)
  const style = useMemo(() => ({ theme, glance }), [theme, glance])

  const get = useThree((state) => state.get)

  useEffect(settle, [settle, theme])
  // Only the overview moves while it opens, not a change of the picture below it.
  useEffect(() => {
    if (overview) settle()
  }, [settle, overview])

  useEffect(() => {
    const locate = () => {
      const { camera, size } = get()
      return surface.current && locateScreen(surface.current, camera, size)
    }
    useConsoleScreen.setState({ locate })
    return () => useConsoleScreen.setState({ ready: false, locate: null })
  }, [get])
  useFrame(({ camera, size, viewport }, delta) => {
    brightness.current = MathUtils.damp(brightness.current, useApp.getState().hovered === 'console' ? HOVERED[theme] : 1, 10, delta)
    material.color.setScalar(brightness.current).lerp(signal.failed, power.alarm * 0.5)

    const { page, ready } = useConsoleScreen.getState()
    // A form that nobody has seen yet is on the screen from the start.
    if (!ready && page?.closest('[data-waiting="true"]')) arrived.current = 1
    arrived.current = Math.min(1, arrived.current + Math.min(delta, 0.05) / ARRIVAL_SECONDS)
    if (page && surface.current && fitsConsole(size.width, size.height)) {
      const share = isLocked(useSession.getState()) ? MathUtils.smootherstep(arrived.current, 0, 1) : 1
      placePage(page, surface.current, camera, size, share)
      if (!page.dataset.seen && isFacing(surface.current, camera)) page.dataset.seen = 'true'
    }
    if (surface.current) {
      surface.current.updateWorldMatrix(true, false)
      const width = widthInView(surface.current, camera, size)
      covered.current = overview && page?.dataset.seen ? covered.current + delta : 0
      // The overview comes and goes over the few large letters. They change while nobody can see them.
      if (overview) {
        if (!glance && covered.current > COVERED_SECONDS) setGlance(true)
      } else if (glance ? width > READABLE.from : width < READABLE.below) setGlance(!glance)
      const needed = (width * viewport.dpr * SPARE) / PICTURE.width
      resize(SCALES.find((scale) => scale >= needed) ?? 1)
    }
    move(Math.min(delta, 0.05))
    if (!ready) useConsoleScreen.setState({ ready: true })
  })

  return (
    <>
      <ConsolePicture paint={paint} style={style} />
      <mesh ref={surface} position={[0, screen.y, FRONT + 0.006]} material={material} raycast={() => null}>
        <planeGeometry args={[screen.width, screen.height]} />
      </mesh>
    </>
  )
}

/** Opens the overview when the raised screen is pressed. */
function Opener() {
  const { locked, closeUp } = useSelection()
  const hovered = useApp((state) => state.hovered === 'console')
  const setHovered = useApp((state) => state.setHovered)
  const opens = !locked && !closeUp

  useEffect(() => {
    if (!hovered || !opens) return
    document.body.style.cursor = 'pointer'
    return () => {
      document.body.style.cursor = ''
    }
  }, [hovered, opens])

  if (!opens) return null
  return (
    <mesh
      visible={false}
      position={[0, lid.height / 2, 0]}
      onClick={(event) => {
        event.stopPropagation()
        setHovered(null)
        openBoard(undefined, useApp.getState().wall)
      }}
      onPointerOver={(event) => {
        event.stopPropagation()
        setHovered('console')
      }}
      onPointerOut={() => setHovered(null)}
    >
      <boxGeometry args={[lid.width, lid.height, lid.thickness]} />
    </mesh>
  )
}

/** Rack console: pulled out on the sign-in page, pushed in with its screen up while the rack runs. */
export function ConsoleDrawer({ y }: { y: number }) {
  const parts = usePart('console')
  const { theme } = useSkin()
  const locked = useSession(isLocked)
  const drawer = useRef<Group>(null)
  const display = useRef<Group>(null)
  const shine = useRef<PointLight>(null)
  /** From 0 when it is pushed in to 1 when it is pulled out. */
  const pulled = useRef(locked ? 1 : 0)

  useFrame((_, delta) => {
    if (!drawer.current || !display.current || !shine.current) return
    const target = locked ? 1 : 0
    if (Math.abs(pulled.current - target) > 0.001) moveShadows()
    pulled.current = prefersReducedMotion() ? target : MathUtils.damp(pulled.current, target, SLIDE_SPEED, Math.min(delta, 0.1))
    drawer.current.position.z = MathUtils.lerp(tray.in, tray.out, pulled.current)
    display.current.rotation.x = MathUtils.lerp(lid.tiltIn, lid.tiltOut, pulled.current)
    shine.current.intensity = MathUtils.lerp(0.8, theme === 'dark' ? 4 : 1.5, pulled.current)
  })

  return (
    <group position-y={y}>
      <PartMesh pieces={parts.frame} />
      <BackPanel pieces={parts.back} depth={layout.console.depth} />
      <group ref={drawer}>
        <PartMesh pieces={parts.tray} />
        <PartMesh pieces={parts.keys} />
        <KeyLight />
      </group>
      <group ref={display} position={[0, hinge.y, hinge.z]}>
        <PartMesh pieces={parts.lid} />
        <Lights positions={screenLight} size={[0.036, 0.036, 0.01]} rule={lightRule} standby={lightStandby} />
        <Screen />
        <Opener />
      </group>
      <pointLight ref={shine} position={[0, 1.7, 1.6]} distance={4.5} color="#ffd9c2" />
    </group>
  )
}
