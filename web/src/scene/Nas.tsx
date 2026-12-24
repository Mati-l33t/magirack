import layout from './layout.json'
import type { Telemetry } from '../data/types'
import { Device } from './Device'
import { BackLights, Lights } from './Lights'
import type { LightRule } from './Lights'
import { usePart } from './parts'
import type { Position } from './parts'
import { BackPanel, InstancedPart, PartMesh } from './PartMesh'
import { useSkin } from './skin'

const spec = layout.nas
const { columns, rows, firstX, pitchX, firstZ, pitchZ } = spec.drives
const LEVELS = 8

const bays = Array.from({ length: columns * rows }, (_, index): Position => [
  firstX + (index % columns) * pitchX,
  firstZ + (rows - 1 - Math.floor(index / columns)) * pitchZ,
  0,
])
const statusLights = bays.map(([x, y]): Position => [x - 0.476, y + 0.035, 0.02])
const levelLights = bays.flatMap(([x, y]) =>
  Array.from({ length: LEVELS }, (_, step): Position => [x - 0.38 + step * 0.036, y - 0.092, 0.01]),
)

const statusRule: LightRule = ({ nas }, index, time, { signal, glow }, target) => {
  const disk = nas?.disks[index]
  if (!disk || nas?.problem) return void target.copy(signal.off)
  const attention = disk.health === 'ok' || disk.health === 'unknown' ? 1 : 0.55 + 0.45 * Math.sin(time * 4)
  const busy = disk.health === 'ok' && Math.sin(time * 27 + index * 3) < (disk.activity ?? 0) * 2 - 1
  target.copy(signal[disk.health]).multiplyScalar(glow * (busy ? 0.15 : attention))
}

const levelRule: LightRule = ({ nas }, index, _time, { signal, glow }, target) => {
  const disk = nas?.disks[Math.floor(index / LEVELS)]
  const lit = disk && !nas?.problem && (index % LEVELS) + 0.5 < ((disk.used ?? 0) / disk.capacity) * LEVELS
  if (!lit) return void target.copy(signal.off)
  target.copy(disk.health === 'ok' || disk.health === 'unknown' ? signal.accent : signal[disk.health]).multiplyScalar(glow * 0.9)
}

const temperature = ({ nas }: Telemetry, index: number) => nas?.disks[index]?.temperature ?? null

const runs = ({ nas }: Telemetry) => !nas?.problem

export function Nas({ y }: { y: number }) {
  const parts = usePart('nas')
  const { drive } = usePart('drive-large')
  const { heat } = useSkin()
  return (
    <Device id="nas" y={y} size={spec} forward={0.5}>
      <PartMesh pieces={parts.body} />
      <PartMesh pieces={parts.lid_cover} />
      <InstancedPart pieces={drive} positions={bays} temperature={temperature} />
      <BackPanel pieces={parts.back} depth={spec.depth}>
        <BackLights spec={spec} runs={runs} />
      </BackPanel>
      {!heat && (
        <>
          <Lights positions={statusLights} size={[0.03, 0.05, 0.012]} rule={statusRule} />
          <Lights positions={levelLights} size={[0.026, 0.014, 0.006]} rule={levelRule} />
        </>
      )}
    </Device>
  )
}
