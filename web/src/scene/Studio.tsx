import { Environment, Lightformer, MeshReflectorMaterial } from '@react-three/drei'
import { useFrame } from '@react-three/fiber'
import { useEffect, useMemo, useRef } from 'react'
import type { RefObject } from 'react'
import { AdditiveBlending, BackSide, Color, DoubleSide, Group, Light, MathUtils, Object3D, PointLight, Quaternion, ShaderMaterial, SpotLight, Vector3 } from 'three'
import type { Camera, ColorRepresentation, Texture } from 'three'
import type { Theme } from '../state/app'
import { lightsProgress } from '../state/themeChange'
import { igniting, rising } from './daylight'
import type { Entry } from './daylight'
import layout from './layout.json'
import type { Position } from './parts'
import { power } from './power'
import { useRackRow } from './rackLayout'
import { moveShadows } from './shadows'
import { useSurfaces } from './surfaces'

/** The rubber feet stand on it. */
export const FLOOR = -0.43
const ROOM = { radius: 34, height: 46 }
/** Edge of one floor tile, and the tiles that the picture shows in a row. */
const TILE = { size: 5.6, count: 2 }
const CONCRETE_SIZE = 19

const LOOK = {
  dark: { background: '#0b0b0d', wall: '#58595c', floor: '#46474b', surroundings: '#0b0b0d' },
  light: { background: '#dededc', wall: '#efeeeb', floor: '#d3d2cf', surroundings: '#8f9194' },
} satisfies Record<Theme, Record<string, string>>

/** Lamp at the back, on the left. Its light can be seen in the air. */
const BEAM: { from: Position; to: Position } = { from: [-11, 25, -14], to: [-3.5, 0, -22] }
const beamLength = new Vector3(...BEAM.from).distanceTo(new Vector3(...BEAM.to))
const beamMiddle = new Vector3(...BEAM.from).lerp(new Vector3(...BEAM.to), 0.5)
const beamTurn = new Quaternion().setFromUnitVectors(
  new Vector3(0, 1, 0),
  new Vector3(...BEAM.from).sub(new Vector3(...BEAM.to)).normalize(),
)

const steady = () => 1
/** Goes out on the way, so that nobody sees the light wander over the wall. */
const dip = (turn: number) => Math.abs(1 - (2 * Math.abs(turn)) / Math.PI)
/** Gets weaker, because the rack is open at the back and does not hide the lamp. */
const fade = (turn: number) => 1 - (0.7 * Math.abs(turn)) / Math.PI

interface Brightness {
  running: number
  /** While the rack is in standby on the sign-in page. */
  standby: number
  /** How the light changes while the lamps turn from the front to the back. */
  course: (turn: number) => number
  entry: Entry
  /** How far typing on the sign-in page brings the light. White cases close to the viewer would be glaring in all of it. */
  typing: number
}

const brightness = (running: number, standby: number, entry: Entry = steady, course: Brightness['course'] = steady, typing = 1): Brightness => ({
  running,
  standby,
  course,
  entry,
  typing,
})
/** Takes the lamps out of standby without a jump. */
const leaving = rising(0, 0.35)
/** How far a lamp is from standby to its full light. The power of the rack brings all of them, typing one after the other. */
const levelOf = (entry: Entry, typing = 1) => Math.max(MathUtils.smoothstep(power.level, 0.15, 1), typing * entry(power.lamps) * leaving(power.lamps))
const mix = ({ running, standby, entry, typing }: Brightness) => MathUtils.lerp(standby, running, levelOf(entry, typing)) * entry(lightsProgress())

/** In the evening the lamps come on one after the other. The orange ones behind the rack burn from the start. */
const NIGHT = {
  beam: igniting(0.36),
  wall: rising(0.4, 0.75),
  main: igniting(0.56),
  others: rising(0.5, 1),
  surroundings: brightness(1.15, 0.62, rising(0.35, 1, 0.1)),
}

/** By day typing mostly lets the sun rise. The lamps only help a little. */
const GENTLE = 0.2

/** In the morning the light grows slowly. */
const DAY = {
  sun: rising(0, 0.55, 0.25),
  main: rising(0.15, 0.85, 0.12),
  sky: rising(0.1, 0.9, 0.35),
  surroundings: brightness(0.62, 0.42, rising(0.1, 0.85, 0.4), steady, GENTLE),
}

interface SpotProps {
  position: Position
  target: Position
  color?: ColorRepresentation
  /** Half of the opening, in radians. */
  angle: number
  light: Brightness
  shadow?: number
  /** Picture that the light throws, like a slide. */
  slide?: Texture
  ref?: RefObject<SpotLight | null>
}

/** The lamps stay where they are while the viewer looks this far to one side, in radians. */
const FRONT_REACH = 0.6
/** Turns the lamps in steps, because their shadows have to be drawn again each time. */
const TURN_STEP = 0.02
const middle = new Vector3(0, 0, -layout.rack.depth / 2)

/** The lamps stand on a turntable that follows the viewer, so the back of the rack is in the same light as its front. */
function turnOf({ position }: Camera) {
  const angle = Math.atan2(position.x - middle.x, position.z - middle.z)
  const turn = (Math.max(0, Math.abs(angle) - FRONT_REACH) / (Math.PI - FRONT_REACH)) * Math.PI
  return Math.sign(angle) * Math.round(turn / TURN_STEP) * TURN_STEP
}

function Spot({ position, target, color = '#ffffff', angle, light, shadow = 0, slide, ref }: SpotProps) {
  const own = useRef<SpotLight>(null)
  const spot = ref ?? own
  const aim = useMemo(() => new Object3D(), [])
  useEffect(() => {
    if (spot.current) spot.current.target = aim
    // A new lamp has no shadows yet.
    moveShadows()
  }, [aim, spot])
  return (
    <>
      <primitive object={aim} position={target} />
      <spotLight
        ref={spot}
        position={position}
        color={color}
        angle={angle}
        penumbra={1}
        map={slide ?? null}
        userData={light}
        castShadow={shadow > 0}
        shadow-mapSize={[shadow || 512, shadow || 512]}
        shadow-bias={-0.0006}
        shadow-normalBias={0.02}
        shadow-radius={5}
        shadow-camera-near={6}
        shadow-camera-far={70}
      />
    </>
  )
}

const EMBER = new Color('#ff7a2a')
const DAYLIGHT = new Color('#cfe0ff')

/** Light from behind that draws the edges of the rack: orange in standby, cool while it runs. */
function Rim() {
  const light = useRef<PointLight>(null)
  useFrame(() => void light.current?.color.lerpColors(EMBER, DAYLIGHT, levelOf(NIGHT.others)))
  return <pointLight ref={light} position={[-7, 6, -10]} userData={brightness(110, 150, NIGHT.others)} />
}

const SUN = { target: [-3.5, 12, -33], color: new Color('#fff1dc'), dawn: new Color('#ff7d33'), light: brightness(11500, 4600, DAY.sun, dip) } as const
/** Where the light of the window falls when the sun comes up: higher on the wall and further to the side. */
const goal = new Vector3(...SUN.target)
const DAWN: Position = [7, 24, -33]
const risen = rising(0, 0.9)
const whitened = rising(0.12, 0.95)
/** The sun waits at the horizon until somebody starts to type. */
const sunProgress = () => Math.min(lightsProgress(), Math.max(power.level, power.lamps))

/** Shines through a window. In the morning its light comes down the wall and turns from orange to white. */
function Sun({ slide }: { slide: Texture }) {
  const sun = useRef<SpotLight>(null)
  const progress = useRef(-1)
  useFrame(() => {
    const now = sunProgress()
    if (!sun.current || progress.current === now) return
    progress.current = now
    sun.current.target.position.set(...DAWN).lerp(goal, risen(now))
    sun.current.color.lerpColors(SUN.dawn, SUN.color, whitened(now))
    moveShadows()
  })
  return <Spot ref={sun} position={[-27, 23, 4]} target={[...SUN.target]} angle={0.31} light={SUN.light} shadow={512} slide={slide} />
}

interface RoomLightsProps {
  theme: Theme
  detailed: boolean
  slide: Texture
  /** Middle of the rack on the right. */
  edge: number
}

/** Room lights follow the power of the rack: in standby only its outline is lit. */
function RoomLights({ theme, detailed, slide, edge }: RoomLightsProps) {
  const lights = useRef<Group>(null)
  const dark = theme === 'dark'
  const shadow = detailed ? 2048 : 1024

  useFrame(({ scene, camera }) => {
    if (!lights.current) return
    const turn = turnOf(camera)
    if (turn !== lights.current.rotation.y) moveShadows()
    lights.current.rotation.y = scene.environmentRotation.y = turn
    scene.environmentIntensity = mix(dark ? NIGHT.surroundings : DAY.surroundings)
    lights.current.traverse((object) => {
      if (!(object instanceof Light)) return
      const light = object.userData as Brightness
      object.intensity = mix(light) * light.course(turn)
    })
  })

  return (
    <group ref={lights} position={middle}>
      <group position={middle.clone().negate()}>
        {dark ? (
          <>
            <ambientLight userData={brightness(0.16, 0.09, NIGHT.others)} />
            <Spot position={[-13, 22, 17]} target={[0.5, 2.6, -2]} angle={0.42} light={brightness(8200, 3000, NIGHT.main)} color="#fff6ee" shadow={shadow} />
            <Spot position={BEAM.from} target={BEAM.to} angle={0.42} light={brightness(7600, 2600, NIGHT.beam, dip)} color="#e6ebf2" />
            <Spot position={[-8, 31, -21]} target={[-2, 8, -34]} angle={0.6} light={brightness(4600, 1700, NIGHT.wall)} color="#dde3ec" />
            <Spot position={[9, 2.5, -17]} target={[15, 13, -30]} angle={0.55} light={brightness(150, 220)} color="#ff6a12" />
            <Spot position={[14, 17, 17]} target={[0, 3, 0]} angle={0.4} light={brightness(3600, 1300, NIGHT.others)} color="#fff0e2" shadow={detailed ? 1024 : 0} />
            <pointLight position={[edge + 5.6, 1.5, -7.6]} color="#ff6a12" userData={brightness(48, 110, steady, fade)} distance={9.5} />
            <pointLight position={[edge + 4.4, 0.9, -4.4]} color="#ff5f00" userData={brightness(9, 26, steady, fade)} distance={12} />
            <Rim />
            <Beam />
          </>
        ) : (
          <>
            <hemisphereLight args={['#ffffff', '#cbc4ba']} userData={brightness(0.3, 0.3, DAY.sky)} />
            <Spot position={[15, 20, 20]} target={[-0.5, 2.2, -3]} angle={0.46} light={brightness(3900, 1700, DAY.main, steady, GENTLE)} color="#fffaf3" shadow={shadow} />
            <Sun slide={slide} />
            <Spot position={[-13, 12, 19]} target={[0, 3, -2]} angle={0.4} light={brightness(1100, 600, DAY.sky, steady, GENTLE)} color="#eef4ff" />
          </>
        )}
      </group>
    </group>
  )
}

/** Soft boxes that only show as reflections on metal and glass. */
function Reflections({ theme }: { theme: Theme }) {
  const dark = theme === 'dark'
  return (
    <Environment key={theme} resolution={256} frames={1}>
      <color attach="background" args={[LOOK[theme].surroundings]} />
      <Lightformer intensity={dark ? 3.4 : 5} position={[-3, 9, 3]} scale={[9, 4, 1]} target={[0, 0, 0]} />
      <Lightformer intensity={dark ? 3.6 : 3} position={[-10, 3, 2]} scale={[5, 8, 1]} target={[0, 0, 0]} />
      <Lightformer intensity={dark ? 1.5 : 2.6} position={[9, 3, 9]} scale={[4, 8, 1]} target={[0, 0, 0]} />
      <Lightformer intensity={dark ? 0.5 : 1.4} position={[0, 0.5, 14]} scale={[16, 3, 1]} target={[0, 0, 0]} />
      {/* Narrow lamps draw the bright lines along the edges of the metal. */}
      <Lightformer intensity={dark ? 9 : 6} position={[-5, 4, 11]} scale={[0.35, 9, 1]} target={[0, 0, 0]} />
      <Lightformer intensity={dark ? 6 : 5} position={[6, 5, 10]} scale={[0.3, 8, 1]} target={[0, 0, 0]} />
      <Lightformer intensity={dark ? 1.6 : 0.15} color="#ff6a1f" position={[11, 1.6, -3]} scale={[3, 5, 1]} target={[0, 0, 0]} />
    </Environment>
  )
}

const beamShader = {
  vertexShader: /* glsl */ `
    varying vec2 vUv;
    varying float facing;
    void main() {
      vUv = uv;
      vec4 seen = modelViewMatrix * vec4(position, 1.0);
      facing = abs(dot(normalize(normalMatrix * normal), normalize(seen.xyz)));
      gl_Position = projectionMatrix * seen;
    }
  `,
  fragmentShader: /* glsl */ `
    uniform vec3 color;
    uniform float strength;
    varying vec2 vUv;
    varying float facing;
    void main() {
      float along = smoothstep(0.0, 0.42, vUv.y);
      gl_FragColor = vec4(color, along * pow(facing, 2.2) * strength);
    }
  `,
}

function Beam() {
  const material = useRef<ShaderMaterial>(null)
  const uniforms = useMemo(() => ({ color: { value: [0.86, 0.92, 1] }, strength: { value: 0 } }), [])
  useFrame(({ camera }) => {
    if (material.current) material.current.uniforms.strength.value = levelOf(NIGHT.beam) * 0.15 * NIGHT.beam(lightsProgress()) * dip(turnOf(camera))
  })
  return (
    <mesh position={beamMiddle} quaternion={beamTurn} raycast={() => null}>
      <cylinderGeometry args={[1, 9, beamLength, 48, 1, true]} />
      <shaderMaterial ref={material} args={[{ ...beamShader, uniforms }]} transparent depthWrite={false} side={DoubleSide} blending={AdditiveBlending} />
    </mesh>
  )
}

const contactShader = {
  vertexShader: /* glsl */ `
    varying vec2 place;
    void main() {
      place = position.xy;
      gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
    }
  `,
  fragmentShader: /* glsl */ `
    uniform vec2 reach;
    uniform float strength;
    varying vec2 place;
    void main() {
      vec2 outside = max(abs(place) - reach, 0.0);
      float shade = 1.0 - smoothstep(0.0, 1.9, length(outside) + 0.12);
      gl_FragColor = vec4(0.0, 0.0, 0.0, shade * shade * strength);
    }
  `,
}

/** Darkness below the rack, where hardly any light of the room arrives. */
function ContactShadow({ theme, x }: { theme: Theme; x: number }) {
  const { innerWidth, postWidth, depth } = layout.rack
  const uniforms = useMemo(
    () => ({ reach: { value: [innerWidth / 2 + postWidth - 0.3, depth / 2 - 0.3] }, strength: { value: theme === 'dark' ? 0.92 : 0.7 } }),
    [innerWidth, postWidth, depth, theme],
  )
  return (
    <mesh rotation-x={-Math.PI / 2} position={[x, FLOOR + 0.012, -depth / 2]} raycast={() => null}>
      <planeGeometry args={[innerWidth + 5, depth + 4]} />
      <shaderMaterial key={theme} args={[{ ...contactShader, uniforms }]} transparent depthWrite={false} />
    </mesh>
  )
}

/** Photo studio around the rack. Its wall can only be seen from the inside, so it never hides the rack. */
export function Studio({ theme, detailed }: { theme: Theme; detailed: boolean }) {
  const surface = useSurfaces()
  const { racks } = useRackRow()
  const dark = theme === 'dark'
  const look = LOOK[theme]
  const maps = useMemo(() => {
    const across = (ROOM.radius * 2) / (dark ? TILE.size * TILE.count : CONCRETE_SIZE)
    const place = (texture: Texture) => {
      // The rack stands in the middle of a tile.
      if (dark) texture.offset.set((0.5 / TILE.count - across / 2) % 1, (0.18 - across / 2) % 1)
      return texture
    }
    return {
      floor: place(surface(dark ? 'tiles' : 'polished', across)),
      floorRough: place(surface(dark ? 'tiles-rough' : 'polished-rough', across)),
      wall: surface(dark ? 'concrete' : 'plaster', (ROOM.radius * 2 * Math.PI) / 24, ROOM.height / 24),
      slide: surface('window', 1),
    }
  }, [surface, dark])
  const floor = { color: look.floor, map: maps.floor, roughnessMap: maps.floorRough, metalness: 0 }

  return (
    <>
      <color attach="background" args={[look.background]} />
      <Reflections theme={theme} />
      <RoomLights theme={theme} detailed={detailed} slide={maps.slide} edge={racks[racks.length - 1].x} />

      <mesh rotation-x={-Math.PI / 2} position-y={FLOOR} receiveShadow raycast={() => null}>
        <circleGeometry args={[ROOM.radius, 96]} />
        {detailed ? (
          <MeshReflectorMaterial
            key={theme}
            {...floor}
            roughness={dark ? 0.74 : 0.62}
            resolution={512}
            mirror={dark ? 0.45 : 0.5}
            mixStrength={dark ? 3 : 1.6}
            mixBlur={1.4}
            blur={[260, 120]}
            depthScale={0.7}
            minDepthThreshold={0.3}
            maxDepthThreshold={1.3}
          />
        ) : (
          <meshStandardMaterial key={theme} {...floor} roughness={dark ? 0.8 : 0.62} />
        )}
      </mesh>
      {racks.map(({ x }) => (
        <ContactShadow key={x} theme={theme} x={x} />
      ))}
      <mesh position-y={FLOOR + ROOM.height / 2} receiveShadow raycast={() => null}>
        <cylinderGeometry args={[ROOM.radius, ROOM.radius, ROOM.height, 96, 1, true]} />
        <meshStandardMaterial
          key={theme}
          color={look.wall}
          map={maps.wall}
          emissive={look.wall}
          emissiveMap={maps.wall}
          emissiveIntensity={dark ? 0 : 0.2}
          roughness={1}
          side={BackSide}
        />
      </mesh>
    </>
  )
}
