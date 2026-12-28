import { useMemo } from 'react'
import type { NasId, NasStatus, Telemetry } from '../data/types'
import { findNas } from '../state/nas'
import { Device } from './Device'
import layout from './layout.json'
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

type Rest<T> = T extends [unknown, ...infer Others] ? Others : never
type NasRule = (nas: NasStatus | undefined, ...rest: Rest<Parameters<LightRule>>) => void

const statusRule: NasRule = (nas, index, time, { signal, glow }, target) => {
  const disk = nas?.disks[index]
  if (!disk || nas?.problem) return void target.copy(signal.off)
  const attention = disk.health === 'ok' || disk.health === 'unknown' ? 1 : 0.55 + 0.45 * Math.sin(time * 4)
  const busy = disk.health === 'ok' && Math.sin(time * 27 + index * 3) < (disk.activity ?? 0) * 2 - 1
  target.copy(signal[disk.health]).multiplyScalar(glow * (busy ? 0.15 : attention))
}

const levelRule: NasRule = (nas, index, _time, { signal, glow }, target) => {
  const disk = nas?.disks[Math.floor(index / LEVELS)]
  const lit = disk && !nas?.problem && (index % LEVELS) + 0.5 < ((disk.used ?? 0) / disk.capacity) * LEVELS
  if (!lit) return void target.copy(signal.off)
  target.copy(disk.health === 'ok' || disk.health === 'unknown' ? signal.accent : signal[disk.health]).multiplyScalar(glow * 0.9)
}

/** What the parts of one NAS show. */
const forNas = (id: NasId) => {
  const light = (rule: NasRule): LightRule => (telemetry, ...rest) => rule(findNas(telemetry, id), ...rest)
  return {
    status: light(statusRule),
    levels: light(levelRule),
    temperature: (telemetry: Telemetry, index: number) => findNas(telemetry, id)?.disks[index]?.temperature ?? null,
    runs: (telemetry: Telemetry) => !findNas(telemetry, id)?.problem,
  }
}

export function Nas({ id, y }: { id: NasId; y: number }) {
  const parts = usePart('nas')
  const { drive } = usePart('drive-large')
  const { heat } = useSkin()
  const shows = useMemo(() => forNas(id), [id])
  return (
    <Device id={id} y={y} size={spec} forward={0.5}>
      <PartMesh pieces={parts.body} />
      <PartMesh pieces={parts.lid_cover} />
      <InstancedPart pieces={drive} positions={bays} temperature={shows.temperature} />
      <BackPanel pieces={parts.back} depth={spec.depth}>
        <BackLights spec={spec} runs={shows.runs} />
      </BackPanel>
      {!heat && (
        <>
          <Lights positions={statusLights} size={[0.03, 0.05, 0.012]} rule={shows.status} />
          <Lights positions={levelLights} size={[0.026, 0.014, 0.006]} rule={shows.levels} />
        </>
      )}
    </Device>
  )
}
