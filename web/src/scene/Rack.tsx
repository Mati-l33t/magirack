import { useFrame } from '@react-three/fiber'
import { useLayoutEffect, useMemo, useRef } from 'react'
import { Mesh, MeshBasicMaterial } from 'three'
import type { DeviceId } from '../data/types'
import { isComputer } from '../state/computers'
import { isNas } from '../state/route'
import { lightsProgress } from '../state/themeChange'
import { Back } from './Back'
import { ConsoleDrawer } from './ConsoleDrawer'
import { STRIPS } from './daylight'
import layout from './layout.json'
import { Nameplate } from './Nameplate'
import { Nas } from './Nas'
import { Cabling, Firewall, Switch } from './Network'
import { usePart } from './parts'
import type { Position } from './parts'
import { InstancedPart, PartMesh } from './PartMesh'
import { breath, climbed, power } from './power'
import { useRackRow } from './rackLayout'
import type { RackPlan } from './rackLayout'
import { Server } from './Server'
import { RACK, useSkin } from './skin'
import { Ups } from './Ups'

const UNIT = layout.rackUnit
const { depth, innerWidth } = layout.rack

function Posts({ units }: { units: number }) {
  const { post_unit: post } = usePart('rack')
  const sections = useMemo(() => Array.from({ length: units }, (_, index): Position => [innerWidth / 2, index * UNIT, 0]), [units])
  return [1, -1].flatMap((side) =>
    [1, -1].map((end) => (
      <group key={`${side}${end}`} scale={[side, 1, end]} position={[0, 0, end === 1 ? 0 : -depth]}>
        <InstancedPart pieces={post} positions={sections} />
      </group>
    )),
  )
}

const EDGE_BOTTOM = 0.06

/** Middle of each light strip: two at the front, two at the back. */
const EDGES = [0.048, -depth - 0.048].flatMap((z) => [-1, 1].map((side): Position => [side * (innerWidth / 2 + 0.33), 0, z]))

/** Light strips in the posts. The light climbs up while the rack starts. */
function EdgeLighting({ height: rackHeight }: { height: number }) {
  const edge = rackHeight - EDGE_BOTTOM * 2
  const { theme, glow, heat, signal } = useSkin()
  const strips = useRef<(Mesh | null)[]>([])
  const idle = useMemo(() => new MeshBasicMaterial({ toneMapped: false }), [])
  const lit = useMemo(() => {
    const color = signal.accent.clone().multiplyScalar(theme === 'dark' ? glow * 0.9 : 1)
    return new MeshBasicMaterial({ color, toneMapped: false })
  }, [glow, signal, theme])

  useFrame(({ clock }) => {
    if (power.alarm > 0) idle.color.copy(signal.off).lerp(signal.failed, power.alarm).multiplyScalar(glow)
    else idle.color.copy(signal.off).lerp(signal.accent, 0.12 + breath(clock.elapsedTime) * 0.22)
    const height = Math.max(0.0001, edge * Math.min(climbed(), theme === 'dark' ? STRIPS(lightsProgress()) : 1))
    for (const strip of strips.current) {
      if (!strip) continue
      strip.scale.y = height
      strip.position.y = EDGE_BOTTOM + height / 2
    }
  })

  if (heat) return null
  return EDGES.map((position, index) => (
    <group key={position.join()} position={position}>
      <mesh position-y={rackHeight / 2} material={idle} raycast={() => null}>
        <boxGeometry args={[0.02, edge, 0.01]} />
      </mesh>
      <mesh
        ref={(mesh) => {
          strips.current[index] = mesh
        }}
        material={lit}
        raycast={() => null}
      >
        <boxGeometry args={[0.022, 1, 0.012]} />
      </mesh>
    </group>
  ))
}

function Machine({ id, y }: { id: DeviceId; y: number }) {
  if (id === 'switch') return <Switch y={y} />
  if (id === 'firewall') return <Firewall y={y} />
  if (id === 'ups') return <Ups y={y} />
  return isComputer(id) ? <Server id={id} y={y} /> : isNas(id) && <Nas id={id} y={y} />
}

function Rack({ plan, first }: { plan: RackPlan; first: boolean }) {
  const frame = usePart('rack')
  const { blank } = usePart('blank')
  const { x, units, height, devices, heights, blanks } = plan
  const blankPositions = useMemo(() => blanks.map((unit): Position => [0, unit * UNIT, 0]), [blanks])

  return (
    <group position-x={x}>
      <PartMesh pieces={frame.base} />
      <group position={[0, height, 0]}>
        <PartMesh pieces={frame.top} />
      </group>
      <Posts units={units} />
      <EdgeLighting height={height} />
      <InstancedPart pieces={blank} positions={blankPositions} />
      {first && <Nameplate place={blanks.includes(0) ? 'panel' : 'frame'} />}
      {heights.console !== undefined && <ConsoleDrawer y={heights.console} />}
      {devices.map((id) => (
        <Machine key={id} id={id} y={heights[id] ?? 0} />
      ))}
      <Back plan={plan} />
    </group>
  )
}

/** The rack, or two of them next to each other, with the cables between the devices. */
export function Racks() {
  const { racks, height } = useRackRow()
  useLayoutEffect(() => {
    power.height = height
  }, [height])
  return (
    <group name={RACK}>
      {racks.map((plan, index) => (
        <Rack key={index} plan={plan} first={index === 0} />
      ))}
      <Cabling />
    </group>
  )
}
