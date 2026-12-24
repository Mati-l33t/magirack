import { useFrame } from '@react-three/fiber'
import { useMemo, useRef } from 'react'
import { AdditiveBlending, Color, ShaderMaterial, Vector2 } from 'three'
import { EMPTY_HOST } from '../data/empty'
import type { ServerId } from '../data/types'
import { findHost } from '../state/hosts'
import { serverOf } from '../state/route'
import { useTelemetry } from '../state/telemetry'
import { heatColor, HOLES } from './skin'
import { useSurfaces } from './surfaces'

/** The grille in the front of the server, as in models/parts.py. */
const GRILLE = { x: -1.415, y: 0.435, width: 1.41, height: 0.72 }

const shader = {
  vertexShader: /* glsl */ `
    varying vec2 place;
    varying vec2 fromMiddle;
    uniform vec2 middle;
    void main() {
      // Models from Blender have their texture coordinates upside down.
      place = vec2(position.x + middle.x, 1.0 - position.y - middle.y);
      fromMiddle = uv * 2.0 - 1.0;
      gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
    }`,
  fragmentShader: /* glsl */ `
    varying vec2 place;
    varying vec2 fromMiddle;
    uniform vec3 color;
    uniform vec2 repeat;
    uniform sampler2D holes;
    void main() {
      float metal = texture2D(holes, place * repeat).g;
      vec2 edge = 1.0 - fromMiddle * fromMiddle;
      float warmth = exp(-2.4 * dot(fromMiddle, fromMiddle)) * edge.x * edge.y;
      gl_FragColor = vec4(color * warmth * mix(1.5, 0.3, metal), 1.0);
    }`,
}

/** Shows the heat of the processors behind the grille of a closed server. */
export function WarmAir({ id }: { id: ServerId }) {
  const surface = useSurfaces()
  const material = useRef<ShaderMaterial>(null)
  const uniforms = useMemo(
    () => ({
      color: { value: new Color(0) },
      holes: { value: surface('holes', 1) },
      middle: { value: new Vector2(GRILLE.x, GRILLE.y) },
      repeat: { value: new Vector2(1 / (HOLES.grille * HOLES.across), 1 / (HOLES.grille * HOLES.up)) },
    }),
    [surface],
  )

  useFrame(() => {
    const { cpuTemperatures } = findHost(useTelemetry.getState().current, serverOf(id)) ?? EMPTY_HOST
    if (!material.current) return
    const color: Color = material.current.uniforms.color.value
    if (cpuTemperatures.length > 0) heatColor(Math.max(...cpuTemperatures), color)
    else color.setScalar(0)
  })

  return (
    <mesh position={[GRILLE.x, GRILLE.y, 0.004]} raycast={() => null}>
      <planeGeometry args={[GRILLE.width, GRILLE.height]} />
      <shaderMaterial ref={material} args={[{ ...shader, uniforms }]} transparent depthWrite={false} blending={AdditiveBlending} />
    </mesh>
  )
}
