import type { Telemetry } from '../data/types'
import { Device } from './Device'
import { drawUps } from './displayPictures'
import layout from './layout.json'
import { Lights } from './Lights'
import type { LightRule } from './Lights'
import { usePart } from './parts'
import type { Position } from './parts'
import { PanelDisplay } from './PanelDisplay'
import { BackPanel, PartMesh } from './PartMesh'
import { useSkin } from './skin'

const spec = layout.ups
const { display, light } = spec
const strip: Position[] = [[0, light.z, 0.029]]

const known = ({ ups }: Telemetry) => (ups && !ups.problem && ups.status ? ups : null)

/** Green while the mains are there. On battery it breathes, faster when the battery is almost empty. */
const stripRule: LightRule = (telemetry, _index, time, { signal, glow }, target) => {
  const ups = known(telemetry)
  if (!ups) return void target.copy(signal.off)
  const color = ups.onBattery ? signal.accent : ups.health === 'unknown' ? signal.ok : signal[ups.health]
  const level = ups.onBattery ? 0.6 + 0.4 * Math.sin(time * ((ups.charge ?? 1) < 0.2 ? 5 : 2)) : 1
  target.copy(color).multiplyScalar(glow * level)
}

export function Ups({ y }: { y: number }) {
  const parts = usePart('ups')
  const { heat } = useSkin()
  return (
    <Device id="ups" y={y} size={spec} forward={0.5}>
      <PartMesh pieces={parts.body} />
      <PartMesh pieces={parts.lid_cover} />
      <BackPanel pieces={parts.back} depth={spec.depth} />
      {!heat && <Lights positions={strip} size={[light.width, 0.02, 0.012]} rule={stripRule} />}
      <PanelDisplay position={[display.x, display.z, 0.0395]} size={[display.width, display.height]} draw={drawUps} />
    </Device>
  )
}
