import { useFrame } from '@react-three/fiber'
import { useMemo, useRef } from 'react'
import { Color, Group, InstancedMesh, MathUtils, Matrix4, Mesh, MeshBasicMaterial, PointLight } from 'three'
import { prefersReducedMotion } from '../state/motion'
import { useSession } from '../state/session'
import { EMPTY_HOST } from '../data/empty'
import type { HostStatus, ServerId, Telemetry } from '../data/types'
import { findHost } from '../state/hosts'
import { serverOf } from '../state/route'
import { useTelemetry } from '../state/telemetry'
import { Device } from './Device'
import { drawServer } from './displayPictures'
import layout from './layout.json'
import { BackLights, Lights } from './Lights'
import type { LightRule, StandbyRule } from './Lights'
import { usePart } from './parts'
import type { Position } from './parts'
import { PanelDisplay } from './PanelDisplay'
import { BackPanel, InstancedPart, PartMesh } from './PartMesh'
import { breath, power, powerAt } from './power'
import { moveShadows } from './shadows'
import { useSkin } from './skin'
import { WarmAir } from './WarmAir'
import { useSelection } from './useSelection'

const spec = layout.server
const SLIDE = 5.4
/** Smaller movements cannot be seen. */
const STILL = 0.002
const FULL_FAN_SPEED = 12_000
/** Turning speed when the machine does not report its fans. */
const USUAL_FAN_SPEED = 4000

const drivePositions = Array.from({ length: spec.drives.columns * spec.drives.rows }, (_, index): Position => {
  const column = Math.floor(index / spec.drives.rows)
  const row = spec.drives.rows - 1 - (index % spec.drives.rows)
  return [spec.drives.firstX + column * spec.drives.pitchX, spec.drives.firstZ + row * spec.drives.pitchZ, 0]
})
const driveLights = drivePositions.map(([x, y]): Position => [x - 0.322, y, 0.02])

const fanPositions = Array.from({ length: spec.fans.count }, (_, index): Position => [
  (index - (spec.fans.count - 1) / 2) * spec.fans.pitch,
  spec.fans.z,
  -spec.fans.y,
])

const cpuPositions = spec.cpus.x.map((x): Position => [x, spec.cpus.z, -spec.cpus.y])
const dimmPositions = spec.cpus.x.flatMap((x) =>
  Array.from({ length: spec.dimms.perCpu }, (_, index): Position => [
    Math.sign(x) * (spec.dimms.firstX + index * spec.dimms.pitch),
    spec.dimms.z,
    -spec.dimms.y,
  ]),
)
const dimmLights = dimmPositions.map(([x, y, z]): Position => [x, y + 0.335, z])

type HostRule = (host: HostStatus, ...rest: Rest<Parameters<LightRule>>) => void
type Rest<Values extends unknown[]> = Values extends [unknown, ...infer Others] ? Others : never

/** Values of one server, read on every frame. */
const readHost = (telemetry: Telemetry, id: ServerId) => findHost(telemetry, serverOf(id)) ?? EMPTY_HOST

/** Turns rules about one server into rules about everything. */
const forHost = (id: ServerId) => {
  const light = (rule: HostRule): LightRule => (telemetry, ...rest) => rule(readHost(telemetry, id), ...rest)
  const temperature = (read: (host: HostStatus, index: number) => number | null) => (telemetry: Telemetry, index: number) => read(readHost(telemetry, id), index)
  return {
    runs: (telemetry: Telemetry) => !readHost(telemetry, id).problem,
    drives: light(driveRule),
    memory: light(memoryRule),
    driveTemperature: temperature(({ disks }, index) => disks[index]?.temperature ?? null),
    cpuTemperature: temperature(({ cpuTemperatures }, index) => cpuTemperatures[index] ?? null),
  }
}

const driveRule: HostRule = (host, index, time, { signal, glow }, target) => {
  const disk = host.disks[index]
  if (!disk || host.problem) return void target.copy(signal.off)
  const busy = disk.health === 'ok' && Math.sin(time * 31 + index * 5) < (disk.activity ?? 0) * 2 - 1
  target.copy(signal[disk.health]).multiplyScalar(busy ? 0.25 : glow)
}

/** On the sign-in page every typed character lights one drive. */
const driveStandby: StandbyRule = (index, { signal, glow }, target) => {
  if (power.alarm > 0) target.copy(signal.off).lerp(signal.failed, power.alarm).multiplyScalar(glow)
  else if (index < useSession.getState().typed) target.copy(signal.accent).multiplyScalar(glow)
  else target.copy(signal.off)
}

const memoryRule: HostRule = (host, index, _time, { signal, glow }, target) => {
  const level = (host.memoryUsed / (host.memoryTotal || 1)) * dimmPositions.length - index
  target.copy(signal.off).lerp(signal.accent, MathUtils.clamp(level, 0, 1))
  if (level > 0) target.multiplyScalar(glow * 0.9)
}

function Fans({ id }: { id: ServerId }) {
  const { frame, rotor } = usePart('fan')
  const { materials, heat, signal, glow } = useSkin()
  const ringColor = useMemo(() => signal.accent.clone().multiplyScalar(glow), [signal, glow])
  const meshes = useRef<(InstancedMesh | null)[]>([])
  const angles = useRef<number[]>(fanPositions.map((_, index) => index))
  const matrix = useRef(new Matrix4())

  useFrame((_, delta) => {
    const { fanSpeeds } = readHost(useTelemetry.getState().current, id)
    fanPositions.forEach((position, index) => {
      angles.current[index] += Math.min(delta, 0.1) * (4 + ((fanSpeeds[index] ?? USUAL_FAN_SPEED) / FULL_FAN_SPEED) * 26)
      matrix.current.makeRotationZ(angles.current[index]).setPosition(...position)
      for (const mesh of meshes.current) mesh?.setMatrixAt(index, matrix.current)
    })
    for (const mesh of meshes.current) if (mesh) mesh.instanceMatrix.needsUpdate = true
  })

  return (
    <>
      <InstancedPart pieces={frame} positions={fanPositions} />
      {rotor.map((piece, index) => (
        <instancedMesh
          key={piece.geometry.uuid}
          ref={(mesh) => {
            meshes.current[index] = mesh
          }}
          args={[piece.geometry, undefined, fanPositions.length]}
          material={materials[piece.material]}
          frustumCulled={false}
          raycast={() => null}
        />
      ))}
      {!heat &&
        fanPositions.map(([x, y, z]) => (
          <mesh key={x} position={[x, y, z + 0.155]} raycast={() => null}>
            <torusGeometry args={[spec.fans.size / 2 - 0.02, 0.008, 8, 64]} />
            <meshBasicMaterial color={ringColor} toneMapped={false} />
          </mesh>
        ))}
    </>
  )
}

function Processor({ id, index, position }: { id: ServerId; index: number; position: Position }) {
  const { theme, heat } = useSkin()
  const material = useRef<MeshBasicMaterial>(null)
  const light = useRef<PointLight>(null)
  const level = useRef(0)

  useFrame((_, delta) => {
    const temperature = readHost(useTelemetry.getState().current, id).cpuTemperatures[index] ?? 0
    level.current = MathUtils.damp(level.current, MathUtils.clamp((temperature - 35) / 50, 0, 1), 3, delta)
    const strength = theme === 'dark' ? 0.75 + level.current * 0.6 : 1
    if (material.current) material.current.color.set('#ff7a1a').lerp(hot, level.current).multiplyScalar(strength)
    if (light.current) light.current.intensity = theme === 'dark' ? level.current * 5 : level.current * 1.5
  })

  if (heat) return null
  return (
    <group position={position}>
      <mesh position={[0, 0.075, 0]} raycast={() => null}>
        <boxGeometry args={[0.86, 0.03, 0.89]} />
        <meshBasicMaterial ref={material} toneMapped={false} />
      </mesh>
      <pointLight ref={light} position={[0, 0.85, 0]} color="#ff6a1f" distance={2.4} decay={2} />
    </group>
  )
}
const hot = new Color('#ff2a12')

export function Server({ id, y }: { id: ServerId; y: number }) {
  const parts = usePart('server')
  const drive = usePart('drive-small').drive
  const { heatsink } = usePart('heatsink')
  const { dimm } = usePart('dimm')
  const { heat } = useSkin()
  const { inside, selected } = useSelection()
  const open = inside && selected === id
  const rules = useMemo(() => forHost(id), [id])
  const display = useMemo(() => drawServer(id), [id])
  const tray = useRef<Group>(null)
  const internals = useRef<Group>(null)
  const cover = useRef<Group>(null)

  useFrame((_, delta) => {
    if (!tray.current || !internals.current || !cover.current) return
    const target = open ? SLIDE : 0
    if (Math.abs(tray.current.position.z - target) > STILL) moveShadows()
    tray.current.position.z = prefersReducedMotion()
      ? target
      : MathUtils.damp(tray.current.position.z, target, 3.2, Math.min(delta, 0.1))
    internals.current.visible = tray.current.position.z > 0.02
    cover.current.visible = !internals.current.visible
  })

  return (
    <Device id={id} y={y} size={spec} forward={0.5}>
      <group ref={tray}>
        <PartMesh pieces={parts.body} />
        <group ref={cover}>
          <PartMesh pieces={parts.lid_cover} />
        </group>
        <InstancedPart pieces={drive} positions={drivePositions} temperature={rules.driveTemperature} />
        {heat ? <WarmAir id={id} /> : <Lights positions={driveLights} size={[0.022, 0.07, 0.012]} rule={rules.drives} standby={driveStandby} />}
        <PanelDisplay position={[-0.23, 0.49, 0.0155]} size={[0.64, 0.22]} draw={display} />
        <PowerRing id={id} />
        <BackPanel pieces={parts.back} depth={spec.depth}>
          <BackLights spec={spec} runs={rules.runs} />
        </BackPanel>
        {/* Hidden from the start: its lamps would count for the first picture and every material would be prepared twice. */}
        <group ref={internals} visible={false}>
          <PartMesh pieces={parts.lid_frame} />
          <PartMesh pieces={parts.lid_glass} />
          <Fans id={id} />
          <InstancedPart pieces={heatsink} positions={cpuPositions} temperature={rules.cpuTemperature} />
          {cpuPositions.map((position, index) => (
            <Processor key={position[0]} id={id} index={index} position={position} />
          ))}
          <InstancedPart pieces={dimm} positions={dimmPositions} />
          {!heat && <Lights positions={dimmLights} size={[0.03, 0.014, 1.2]} rule={rules.memory} />}
        </group>
      </group>
    </Device>
  )
}

/** Ring around the power button: orange and breathing in standby or before a server is connected, green when running, red without an answer. */
function PowerRing({ id }: { id: ServerId }) {
  const { signal, glow } = useSkin()
  const mesh = useRef<Mesh>(null)
  const material = useRef<MeshBasicMaterial>(null)

  useFrame(({ clock }) => {
    if (!mesh.current || !material.current) return
    const host = readHost(useTelemetry.getState().current, id)
    const level = host.id === '' ? 0 : powerAt(mesh.current.matrixWorld.elements[13])
    const { color } = material.current
    if (power.alarm > 0) color.copy(signal.failed).multiplyScalar(glow)
    else color.copy(signal.accent).multiplyScalar((0.35 + breath(clock.elapsedTime) * 0.9) * glow)
    color.lerp(running.copy(host.problem ? signal.failed : signal.ok).multiplyScalar(glow), level)
  })

  return (
    <mesh ref={mesh} position={[0.4, 0.49, 0.021]} raycast={() => null}>
      <torusGeometry args={[0.086, 0.008, 10, 48]} />
      <meshBasicMaterial ref={material} toneMapped={false} />
    </mesh>
  )
}
const running = new Color()
