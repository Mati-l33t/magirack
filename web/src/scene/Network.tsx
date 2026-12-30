import { RoundedBox } from '@react-three/drei'
import { useFrame } from '@react-three/fiber'
import { useMemo, useRef } from 'react'
import { Color, MathUtils, ShaderMaterial } from 'three'
import type { Material } from 'three'
import type { DeviceId, NasId, SwitchPort, Telemetry } from '../data/types'
import { readComputer, useComputers } from '../state/computers'
import type { ComputerId } from '../state/computers'
import { findNas, useNasServers } from '../state/nas'
import { isNas } from '../state/route'
import { useTelemetry } from '../state/telemetry'
import { at, crossLink, DROP, internetRoute, LANE, linkRoute, moved, patchRoute, patchStrap, routesFrom, SIDE, STRAP } from './cableRoutes'
import type { MachineId, SideCables } from './cableRoutes'
import { Device } from './Device'
import { drawFirewall } from './displayPictures'
import layout from './layout.json'
import { Lights } from './Lights'
import type { LightRule } from './Lights'
import { usePart } from './parts'
import type { Position } from './parts'
import { PanelDisplay } from './PanelDisplay'
import { BackPanel, InstancedPart, PartMesh } from './PartMesh'
import { power } from './power'
import { useRackRow } from './rackLayout'
import { useSkin } from './skin'
import { bundle, curveThrough, tube } from './tubes'
import { useDisposal } from './useDisposal'

const { firewall: firewallSpec, switch: switchSpec } = layout
const firewallPort = (index: number): Position => [
  firewallSpec.ports.firstX + index * firewallSpec.ports.pitch,
  firewallSpec.ports.z,
  0,
]
const wanPort = firewallPort(0)
const lanPort = firewallPort(1)

/** Copper ports are numbered in pairs: even on top, odd below. */
function switchPort(number: number): Position {
  const { firstX, pitchX, blockGap, block, z } = switchSpec.ports
  const column = Math.floor((number - 1) / 2)
  return [firstX + column * pitchX + blockGap * Math.floor(column / block), z[number % 2], 0]
}

const switchLights = switchSpec.lights.z.flatMap((z) =>
  Array.from({ length: switchSpec.ports.columns }, (_, column): Position => [
    switchSpec.lights.firstX + column * switchSpec.lights.pitchX,
    z,
    0.004,
  ]),
)

const statusLights = switchSpec.lights.status.map(([x, z]): Position => [x, z, 0.004])
const statusRule: LightRule = (_telemetry, _index, _time, { signal, glow }, target) =>
  void target.copy(signal.ok).multiplyScalar(glow)

/** Rows from the top: link and PoE of the even ports, then link and PoE of the odd ports. */
const switchRule: LightRule = (telemetry, index, time, { signal, glow }, target) => {
  const { columns } = switchSpec.ports
  const row = Math.floor(index / columns)
  const even = row < 2
  const showsLink = row % 2 === 0
  const port = telemetry.switch?.ports[(index % columns) * 2 + (even ? 1 : 0)]
  const lit = showsLink ? port?.speed != null : port?.powered
  if (!port || !lit) return void target.copy(signal.off)
  const busy = showsLink && Math.sin(time * (14 + (index % 5) * 5) + index) < Math.min(0.6, (port.received ?? 0) / 200) - 0.7
  target.copy(signal.ok).multiplyScalar(busy ? 0.25 : glow)
}

const firewallLights = Array.from({ length: firewallSpec.ports.count }, (_, index): Position => [
  firewallSpec.ports.firstX + index * firewallSpec.ports.pitch,
  firewallSpec.ports.z + 0.1,
  0.012,
])
const firewallRule: LightRule = (_telemetry, index, time, { signal, glow }, target) => {
  if (index > 1) return void target.copy(signal.off)
  target.copy(index === 0 ? signal.accent : signal.ok).multiplyScalar(Math.sin(time * 23 + index * 2) > -0.4 ? glow : 0.3)
}

const pulseShader = {
  vertexShader: /* glsl */ `
    varying vec2 vUv;
    void main() {
      vUv = uv;
      gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
    }
  `,
  fragmentShader: /* glsl */ `
    uniform vec3 color;
    uniform float offset;
    uniform float pulses;
    uniform float strength;
    varying vec2 vUv;
    void main() {
      float phase = fract(vUv.x * pulses - offset);
      float body = pow(phase, 16.0);
      if (body < 0.01) discard;
      gl_FragColor = vec4(color, body * strength * 0.7);
      #include <colorspace_fragment>
    }
  `,
}

interface CableProps {
  points: Position[]
  color: string
  /** Throughput in Mbit/s. */
  traffic: (telemetry: Telemetry) => number
  reverse?: boolean
}

function Cable({ points, color, traffic, reverse = false }: CableProps) {
  const { theme, blending, heat } = useSkin()
  const pulse = useRef<ShaderMaterial>(null)
  const speed = useRef(0)
  const { jacket, halo, length } = useMemo(() => {
    const curve = curveThrough(points)
    const segments = Math.max(64, points.length * 10)
    return { jacket: tube(curve, segments, 0.025, 10), halo: tube(curve, segments, 0.0275, 10), length: curve.getLength() }
  }, [points])
  useDisposal(jacket)
  useDisposal(halo)
  const uniforms = useMemo(
    () => ({ color: { value: new Color('#ffe9d2') }, offset: { value: 0 }, pulses: { value: length / 2.4 }, strength: { value: 0 } }),
    [length],
  )

  useFrame((_, delta) => {
    if (!pulse.current) return
    pulse.current.uniforms.strength.value = power.level
    const target = 0.12 + Math.log10(1 + traffic(useTelemetry.getState().current)) * 0.55
    speed.current = MathUtils.damp(speed.current, target, 2, delta)
    pulse.current.uniforms.offset.value += (reverse ? -1 : 1) * speed.current * Math.min(delta, 0.1)
  })

  return (
    <>
      <mesh geometry={jacket} castShadow raycast={() => null}>
        <meshStandardMaterial color={heat ? COLD_CABLE : color} roughness={0.42} metalness={0} />
      </mesh>
      {!heat && (
        <mesh geometry={halo} raycast={() => null}>
          <shaderMaterial
            key={theme}
            ref={pulse}
            args={[{ ...pulseShader, uniforms }]}
            transparent
            depthWrite={false}
            blending={blending}
          />
        </mesh>
      )}
    </>
  )
}

export function Switch({ y }: { y: number }) {
  const { body, back } = usePart('switch')
  return (
    <Device id="switch" y={y} size={switchSpec}>
      <PartMesh pieces={body} />
      <BackPanel pieces={back} depth={switchSpec.depth} />
      <Lights positions={switchLights} size={[0.022, 0.016, 0.006]} rule={switchRule} />
      <Lights positions={statusLights} size={[0.03, 0.02, 0.006]} rule={statusRule} />
    </Device>
  )
}

export function Firewall({ y }: { y: number }) {
  const { body, back } = usePart('firewall')
  return (
    <Device id="firewall" y={y} size={firewallSpec}>
      <PartMesh pieces={body} />
      <BackPanel pieces={back} depth={firewallSpec.depth} />
      <Lights positions={firewallLights} size={[0.05, 0.012, 0.008]} rule={firewallRule} />
      <PanelDisplay position={[1.73, firewallSpec.height / 2, 0.0115]} size={[0.67, 0.21]} draw={drawFirewall} />
    </Device>
  )
}

/** Straps that hold the cables on the left side of a rack together. */
function Straps({ x, from, targets, arriving = false }: SideCables) {
  const { materials } = useSkin()
  const width = targets.length * LANE + 0.05
  const middle = x - SIDE - ((targets.length - 1) * LANE) / 2
  const lowest = Math.min(...targets)
  const places: { at: Position; size: Position }[] = [
    ...(arriving ? [] : [{ at: [x + STRAP, from - 0.01, 0.27 + width / 2] as Position, size: [0.1, 0.09, width] as Position }]),
    { at: [middle, from - 0.55, -0.26], size: [width, 0.1, 0.09] },
    { at: [middle, (from + lowest) / 2, -0.31], size: [width, 0.1, 0.09] },
  ]
  // A cable that does not run down the post leaves the straps empty.
  const held = from - lowest > DROP ? places : places.slice(0, arriving ? 0 : 1)
  return held.map((place) => <Strap key={place.at.join()} {...place} material={materials.rubber} />)
}

function Strap({ at: position, size, material }: { at: Position; size: Position; material: Material }) {
  return <RoundedBox args={size} radius={0.02} position={position} material={material} castShadow raycast={() => null} />
}

/** Plugs in the sockets of a device. */
function Plugs({ ports, height, quiet = false }: { ports: Position[]; height: number; quiet?: boolean }) {
  const { plug } = usePart('plug')
  const pieces = useMemo(
    () => plug.map((piece) => (quiet && piece.material === 'jacket' ? { ...piece, material: 'plastic' as const } : piece)),
    [plug, quiet],
  )
  const positions = useMemo(() => ports.map((port) => at(port, height)), [ports, height])
  return positions.length > 0 && <InstancedPart pieces={pieces} positions={positions} />
}

/** Plugs in the sockets on the back of devices. */
function BackPlugs({ sockets }: { sockets: Position[] }) {
  const turned = useMemo(() => sockets.map(([x, y, z]): Position => [-x, y, -z]), [sockets])
  return (
    <group rotation-y={Math.PI}>
      <Plugs ports={turned} height={0} />
    </group>
  )
}

/** The model has 24 copper ports. A bigger switch shows only the first ones. */
const isDrawn = ({ kind, number }: SwitchPort) => kind === 'copper' && number <= switchSpec.ports.columns * 2

/** Port of the switch for each device in the rack. */
type RackLinks = Partial<Record<DeviceId, number>>

/** Used until the switch tells where the devices of the rack are connected. */
const FIREWALL_LINK = 1
const NAS_LINK = 11
const USUAL_LINKS = [9, 13, 15, 7, 5, 3]

/** Ports whose cables are drawn individually because the other end is in the rack. */
function useRackLinks(servers: ComputerId[], nasServers: NasId[]): RackLinks {
  const links = useTelemetry(({ current }) => {
    const found = new Map<DeviceId, number>()
    for (const port of current.switch?.ports ?? []) {
      if (port.rack && isDrawn(port) && !found.has(port.rack)) found.set(port.rack, port.number)
    }
    const free = USUAL_LINKS.filter((number) => ![...found.values()].includes(number))
    const usual = (id: DeviceId, number = 0) => found.has(id) || !number || found.set(id, number)
    usual('firewall', FIREWALL_LINK)
    if (nasServers.length > 0) usual(nasServers[0], NAS_LINK)
    for (const id of [...servers, ...nasServers]) if (!found.has(id)) usual(id, free.shift())
    return JSON.stringify([...found])
  })
  return useMemo(() => Object.fromEntries(JSON.parse(links) as [DeviceId, number][]), [links])
}

/** Port of a firewall that connects the rack without a switch. The first one leads to the internet, the next two are for the first server and the first NAS. */
function directPort(id: MachineId, [server, ...servers]: ComputerId[], [nas, ...others]: NasId[]) {
  const number = [server, nas, ...servers, ...others].indexOf(id) + 1
  return number < firewallSpec.ports.count ? firewallPort(number) : null
}

function PatchCables({ height, color, links }: { height: number; color: string; links: RackLinks }) {
  const { heat, materials } = useSkin()
  const linked = useTelemetry(({ current }) =>
    (current.switch?.ports ?? [])
      .filter((port) => isDrawn(port) && port.speed !== null && !Object.values(links).includes(port.number))
      .map(({ number }) => number)
      .join(),
  )

  const ports = useMemo(() => (linked ? linked.split(',').map((number) => switchPort(Number(number))) : []), [linked])
  const geometry = useMemo(
    () => bundle(ports.map((port, index) => patchRoute(port, height, index, ports.length)), 0.022),
    [ports, height],
  )
  useDisposal(geometry)

  if (!geometry) return null
  return (
    <>
      <mesh geometry={geometry} castShadow raycast={() => null}>
        <meshStandardMaterial color={heat ? COLD_CABLE : color} roughness={0.5} metalness={0} />
      </mesh>
      <Plugs ports={ports} height={height} quiet />
      {ports.length > 1 && <Strap {...patchStrap(height, ports.length)} material={materials.rubber} />}
    </>
  )
}

/** Darker than the orange of the app, because the lamps of the studio brighten it. */
const ORANGE = { dark: '#b84000', light: '#d44c00' }
const COLD_CABLE = '#1a1c22'

const trafficOf = (id: MachineId) => (telemetry: Telemetry) => {
  if (!isNas(id)) return readComputer(telemetry, id).cpu * 600
  const nas = findNas(telemetry, id)
  return (nas?.received ?? 0) + (nas?.sent ?? 0)
}

function MachineCable({ id, points, color }: { id: MachineId; points: Position[]; color: string }) {
  const traffic = useMemo(() => trafficOf(id), [id])
  return <Cable points={points} color={color} traffic={traffic} />
}

export function Cabling() {
  const { theme } = useSkin()
  const { ring } = usePart('rack')
  const { places } = useRackRow()
  const servers = useComputers()
  const nasServers = useNasServers()
  const links = useRackLinks(servers, nasServers)
  const quiet = theme === 'dark' ? '#17181a' : '#3a3b3f'
  const network = places.switch
  const firewall = places.firewall
  const start = network ?? firewall

  const { machines, straps, rings } = useMemo(() => {
    if (!start) return { machines: [], straps: [], rings: [] }
    return routesFrom(start, places, [...servers, ...nasServers], (id) => {
      const port = network ? links[id] && switchPort(links[id]) : directPort(id, servers, nasServers)
      return port || null
    })
  }, [places, start, network, links, servers, nasServers])
  const uplink = useMemo(() => switchPort(links.firewall ?? FIREWALL_LINK), [links])
  const link = useMemo(() => {
    if (!network || !firewall) return null
    if (network.rack === firewall.rack) return moved(linkRoute(uplink, network.y, lanPort, firewall.y), network.x)
    const [from, to] = [moved([at(uplink, network.y)], network.x), moved([at(lanPort, firewall.y)], firewall.x)]
    return crossLink(from[0], network.x, to[0], firewall.x, machines.length)
  }, [network, firewall, uplink, machines])
  const internet = useMemo(() => firewall && moved(internetRoute(wanPort, firewall.y), firewall.x), [firewall])

  const drawn = useMemo(() => machines.map(({ points }) => points), [machines])
  const sockets = useMemo(() => drawn.map((points): Position => at(points[points.length - 1], 0, 0.06)), [drawn])
  return (
    <>
      {start && (
        <>
          {machines.map(({ id, points }) => (
            <MachineCable key={id} id={id} points={points} color={ORANGE[theme]} />
          ))}
          {straps.map((group) => (
            <Straps key={group.x} {...group} />
          ))}
          <Plugs ports={drawn.map(([[x, y]]) => [x, y - start.y, 0])} height={start.y} />
          <BackPlugs sockets={sockets} />
          {rings.length > 0 && <InstancedPart pieces={ring} positions={rings} />}
        </>
      )}
      {network && (
        <group position-x={network.x}>
          <PatchCables height={network.y} color={quiet} links={links} />
          {firewall && <Plugs ports={[uplink]} height={network.y} />}
        </group>
      )}
      {link && <Cable points={link} color={ORANGE[theme]} traffic={(telemetry) => telemetry.firewall?.download ?? 0} reverse />}
      {firewall && internet && (
        <>
          <Cable points={internet} color={quiet} traffic={(telemetry) => telemetry.firewall?.download ?? 0} reverse />
          <group position-x={firewall.x}>
            {network && <Plugs ports={[lanPort]} height={firewall.y} />}
            <Plugs ports={[wanPort]} height={firewall.y} quiet />
          </group>
        </>
      )}
    </>
  )
}
