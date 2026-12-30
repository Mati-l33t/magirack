import { CameraControls } from '@react-three/drei'
import { useFrame, useThree } from '@react-three/fiber'
import { useEffect, useRef } from 'react'
import { MathUtils, PerspectiveCamera, Spherical, Vector3 } from 'three'
import { useApp } from '../state/app'
import { CLOSE_UP, fitsConsole, SIGN_IN_FIT, TOP_BAR } from '../state/consoleScreen'
import { useFrameSize } from '../state/frame'
import { prefersReducedMotion } from '../state/motion'
import layout from './layout.json'
import type { Position } from './parts'
import { RACK_PITCH, useRackRow } from './rackLayout'
import type { RackRow } from './rackLayout'
import { useRackInView } from './rackView'
import { useNames } from './useNames'
import { useSelection } from './useSelection'

interface View {
  target: Position
  /** Direction from the target to the camera. */
  from: Position
  /** World size that has to stay visible next to the page. */
  fit: [width: number, height: number]
}

/** The opened server from above. Its height counts from the lower edge of the server. */
const INSIDE_VIEW: View = { target: [0, 0.13, 1.9], from: [-0.36, 0.66, 0.66], fit: [8, 6.9] }
/** The whole rack, when it has the smallest size. */
const RACK_VIEW: View = { target: [-0.25, 3.72, -1.9], from: [-0.47, 0.16, 0.87], fit: [9.2, 10.3] }
/** Two racks, from their front, so that neither hides the other. */
const ROW_VIEW: View = { target: [0, 3.72, -1.2], from: [-0.1, 0.16, 0.98], fit: [RACK_PITCH + 6, 10.3] }
/** The whole rack next to the page of a device, from closer to its front. */
const PAGE_VIEW: View = { target: [-0.15, 3.72, -1.6], from: [-0.36, 0.13, 0.93], fit: [8, 10.4] }

/** Matches the layout breakpoints and sizes in app.css. */
const PAGE_BREAKPOINT = 900
const PAGE_WIDTH_RATIO = 0.6
const PAGE_HEIGHT_RATIO = 0.66
const SIGN_IN_WIDTH_RATIO = 0.44
const SIGN_IN_HEIGHT_RATIO = 0.42
/** Height of the temperature scale with the space around it, in pixels. */
const HEAT_SCALE_ROOM = 52
/** The same for the switch between two racks. */
const RACK_SWITCH_ROOM = 56

/** The heights of the next three views count from the lower edge of the console. */
/** The sign-in form is on the screen of the console. */
const SIGN_IN_VIEW: View = { target: [0, 1.16, 1], from: [-0.17, 0.24, 0.96], fit: [SIGN_IN_FIT.width, SIGN_IN_FIT.height] }
/** The overview is on the screen of the console, seen straight from the front. */
const { hinge, lid, screen } = layout.console
const CLOSE_UP_VIEW: View = {
  target: [0, hinge.y + screen.y * Math.cos(lid.tiltIn), hinge.z + screen.y * Math.sin(lid.tiltIn) + lid.thickness / 2],
  from: [0, -Math.sin(lid.tiltIn), Math.cos(lid.tiltIn)],
  fit: [CLOSE_UP.width, CLOSE_UP.height],
}
/** The sign-in form stands next to the rack or below it. */
const SIGN_IN_BESIDE: View = { target: [0, 0.21, 0.6], from: [-0.4, 0.2, 0.9], fit: [5.6, 5.6] }

const shift = ({ target: [x, y, z], ...view }: View, side: number, height: number): View => ({ ...view, target: [x + side, y + height, z] })
/** The same from the other side. */
const mirror = ({ target: [x, y, z], from: [side, up, front], fit }: View): View => ({ target: [-x, y, z], from: [-side, up, front], fit })

/** A taller rack is seen from further away. */
const wholeRack = (view: View, side: number, { extra }: RackRow): View => ({ ...shift(view, side, extra / 2), fit: [view.fit[0], view.fit[1] + extra] })

/** Room for the names next to the rack, in pixels: the line, and about the width of the longest name. */
const nameRoom = (names: string[], compact: boolean) => {
  const [line, letter] = compact ? [34, 7.2] : [96, 9]
  return Math.max(0, ...names.map((name) => name.length)) * letter + line
}

const SMOOTH_TIME = 0.55
/** The first move after signing in is slower, so the rack can be seen starting. */
const OPENING_SMOOTH_TIME = 1.05
const OPENING_MOVE_SECONDS = 3.5
/** The way to the screen of the console and back takes as long as the overview needs to appear on it. */
const GLIDE = { smoothTime: 0.72, seconds: 2.4 }

/** Slow drift on the sign-in page, in radians. */
const DRIFT = 0.03
const FOLLOW = { azimuth: 0.05, polar: 0.02 }

export function CameraRig() {
  const { locked, selected, beside, inside, closeUp } = useSelection()
  const controls = useRef<CameraControls>(null)
  const started = useRef(false)
  const wasLocked = useRef(false)
  const wasCloseUp = useRef(closeUp)
  const orbit = useRef(new Spherical())
  const pointer = useRef({ x: 0, y: 0 })
  const width = useThree((state) => state.size.width)
  const height = useThree((state) => state.size.height)
  const camera = useThree((state) => state.camera)
  const hasNames = useApp((state) => state.signs)
  const names = useNames()
  const inView = useRackInView()
  const bars = useFrameSize()
  const row = useRackRow()
  const pair = row.racks.length > 1
  // On small windows the scale of the heat view lies below the rack instead of beside it.
  const scaleRoom = useApp((state) => state.heat) && width < PAGE_BREAKPOINT ? HEAT_SCALE_ROOM : 0
  const switchRoom = pair && inView !== null ? RACK_SWITCH_ROOM : 0
  /** The names of the left one of two racks stand at its left side. */
  const longestOf = (left: boolean) =>
    names
      .filter(([id]) => (pair && row.places[id]?.rack === 0) === left && (inView === null || row.places[id]?.rack === inView))
      .reduce((longest, [, name]) => (name.length > longest.length ? name : longest), '')
  const [leftName, rightName] = [longestOf(true), longestOf(false)]

  useEffect(() => {
    const rig = controls.current
    if (!rig || !(camera instanceof PerspectiveCamera)) return
    const compact = width < PAGE_BREAKPOINT
    const formOutside = locked && !fitsConsole(width, height)
    const consoleView = formOutside ? SIGN_IN_BESIDE : locked ? SIGN_IN_VIEW : CLOSE_UP_VIEW
    const opened = selected && row.places[selected]
    const side = inView === null ? 0 : row.racks[inView].x
    // The left one of two racks is seen from the right, so that its names have nothing behind them.
    const single = pair && inView === 0 ? mirror(RACK_VIEW) : RACK_VIEW
    const unlockedView = inside && opened ? shift(INSIDE_VIEW, opened.x, opened.y) : wholeRack(beside ? PAGE_VIEW : inView === null ? ROW_VIEW : single, side, row)
    const { target, from, fit } = locked || closeUp ? shift(consoleView, row.console.x, row.console.y) : unlockedView

    // Space at each side that something else covers. The page of a device is on the right or, on small windows, below.
    const covered = { top: 0, right: 0, bottom: 0, left: 0 }
    if (formOutside && compact) covered.bottom = height * SIGN_IN_HEIGHT_RATIO
    else if (formOutside) covered.left = width * SIGN_IN_WIDTH_RATIO
    else if (closeUp) covered.top = TOP_BAR
    else if (!locked) {
      covered.top = bars.top
      if (beside && compact) covered.bottom = height * PAGE_HEIGHT_RATIO
      else if (beside) {
        covered.right = width * PAGE_WIDTH_RATIO
        covered.bottom = bars.timeline
      } else {
        covered.left = bars.left + (hasNames && leftName ? nameRoom([leftName], compact) : 0)
        covered.bottom = bars.bottom + bars.timeline + scaleRoom + switchRoom
        covered.right = hasNames && rightName ? nameRoom([rightName], compact) : 0
      }
    }

    const freeWidth = width - covered.left - covered.right
    const freeHeight = height - covered.top - covered.bottom
    const worldPerPixel = Math.max(fit[0] / freeWidth, fit[1] / freeHeight)
    const distance = (worldPerPixel * height) / (2 * Math.tan(MathUtils.degToRad(camera.fov / 2)))

    const offset = new Vector3(...from).setLength(distance)
    const position = offset.clone().add(new Vector3(...target))
    const smooth = started.current && !prefersReducedMotion()
    orbit.current.setFromVector3(offset)
    rig.setLookAt(position.x, position.y, position.z, ...target, smooth)
    rig.setFocalOffset(((covered.right - covered.left) / 2) * worldPerPixel, ((covered.bottom - covered.top) / 2) * worldPerPixel, 0, smooth)
    started.current = true

  }, [camera, locked, selected, beside, inside, closeUp, width, height, hasNames, leftName, rightName, scaleRoom, switchRoom, row, pair, inView, bars])

  useEffect(() => {
    const rig = controls.current
    const opening = wasLocked.current && !locked
    const gliding = wasCloseUp.current !== closeUp
    wasLocked.current = locked
    wasCloseUp.current = closeUp
    if (!(opening || gliding) || !rig) return
    rig.smoothTime = opening ? OPENING_SMOOTH_TIME : GLIDE.smoothTime
    const timer = setTimeout(
      () => {
        rig.smoothTime = SMOOTH_TIME
      },
      (opening ? OPENING_MOVE_SECONDS : GLIDE.seconds) * 1000,
    )
    return () => {
      clearTimeout(timer)
      rig.smoothTime = SMOOTH_TIME
    }
  }, [locked, closeUp])

  useEffect(() => {
    if (!locked) return
    const follow = ({ clientX, clientY }: PointerEvent) => {
      pointer.current = { x: (clientX / window.innerWidth) * 2 - 1, y: (clientY / window.innerHeight) * 2 - 1 }
    }
    window.addEventListener('pointermove', follow)
    return () => window.removeEventListener('pointermove', follow)
  }, [locked])

  useFrame(({ clock }) => {
    if (!locked || prefersReducedMotion()) return
    const { x, y } = pointer.current
    controls.current?.rotateTo(
      orbit.current.theta + Math.sin(clock.elapsedTime * 0.22) * DRIFT - x * FOLLOW.azimuth,
      orbit.current.phi - y * FOLLOW.polar,
      true,
    )
  })

  return (
    <CameraControls
      ref={controls}
      makeDefault
      enabled={!locked && !closeUp}
      minDistance={3}
      maxDistance={48 + row.extra * 3}
      minPolarAngle={0.25}
      maxPolarAngle={1.52}
      smoothTime={SMOOTH_TIME}
      draggingSmoothTime={0.12}
    />
  )
}
