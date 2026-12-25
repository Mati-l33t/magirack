import { useMemo } from 'react'
import { useApp } from '../state/app'
import { useComputers } from '../state/computers'
import { FLOOR_BOX, mainsRoute, powerCords, STRIP } from './cableRoutes'
import layout from './layout.json'
import { Lights } from './Lights'
import type { LightRule } from './Lights'
import { usePart } from './parts'
import type { Position } from './parts'
import { InstancedPart, PartMesh } from './PartMesh'
import { useRackPlan } from './rackLayout'
import { useSkin } from './skin'
import { FLOOR } from './Studio'
import { bundle } from './tubes'
import { useDisposal } from './useDisposal'

const UNIT = layout.rackUnit
/** The parts are modelled as seen from behind, so they stand in a group that is turned around. */
const turned = ([x, y, z]: Position): Position => [-x, y, -z]

/** Rails of the deep devices. */
function Rails() {
  const { rail } = usePart('rack')
  const { nas, ups } = useApp((state) => state.integrations)
  const servers = useComputers()
  const { heights } = useRackPlan()
  const places = useMemo(() => [...servers, ...(nas ? (['nas'] as const) : []), ...(ups ? (['ups'] as const) : [])].map((id): Position => [0, heights[id], 0]), [servers, nas, ups, heights])
  return <InstancedPart pieces={rail} positions={places} />
}

const stripRule: LightRule = (_telemetry, _index, _time, { signal, glow }, target) => void target.copy(signal.ok).multiplyScalar(glow)

/** Power strip next to the rear post, with a cord to every device. */
function Power() {
  const { section, head, foot, floor_box: floorBox } = usePart('power')
  const { mains } = usePart('plug')
  const { materials } = useSkin()
  const present = useApp((state) => state.integrations)
  const servers = useComputers()
  const plan = useRackPlan()
  const { units, height } = plan

  const sections = useMemo(() => Array.from({ length: units }, (_, index): Position => [0, index * UNIT, 0]), [units])
  const light = useMemo((): Position[] => [[0.085, height - 0.1, 0.018]], [height])
  const { cords, plugs } = useMemo(() => {
    const all = powerCords(plan, servers, present)
    return {
      cords: bundle(all.map(({ points }) => points), 0.028),
      plugs: all.flatMap(({ inlet, outlet }) => [turned(inlet), turned(outlet)]),
    }
  }, [plan, servers, present])
  const supply = useMemo(() => bundle([mainsRoute()], 0.036), [])
  useDisposal(cords)
  useDisposal(supply)

  return (
    <>
      <group rotation-y={Math.PI}>
        <group position={turned([STRIP.x, 0, STRIP.front])}>
          <InstancedPart pieces={section} positions={sections} />
          <group position-y={height}>
            <PartMesh pieces={head} />
          </group>
          <PartMesh pieces={foot} />
          <Lights positions={light} size={[0.03, 0.03, 0.01]} rule={stripRule} />
        </group>
        <group position={turned([FLOOR_BOX.x, FLOOR, FLOOR_BOX.z])}>
          <PartMesh pieces={floorBox} />
        </group>
        <InstancedPart pieces={mains} positions={plugs} />
      </group>
      {cords && <mesh geometry={cords} material={materials.rubber} castShadow receiveShadow raycast={() => null} />}
      {supply && <mesh geometry={supply} material={materials.rubber} castShadow raycast={() => null} />}
    </>
  )
}

/** Everything behind the devices: what holds them and what they are connected to. */
export function Back() {
  return (
    <>
      <Rails />
      <Power />
    </>
  )
}
