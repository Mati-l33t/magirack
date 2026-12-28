import { useApp } from '../state/app'
import type { DeviceId } from '../state/app'
import { useConsoleScreen } from '../state/consoleScreen'
import { useTelemetry } from '../state/telemetry'
import layout from './layout.json'
import { usePin } from './pins'
import { sizeOf, useRackPlan } from './rackLayout'
import { useNames } from './useNames'
import { useSelection } from './useSelection'

const { innerWidth, postWidth } = layout.rack
const EDGE = innerWidth / 2 + postWidth - 0.05

function Callout({ id, name, y }: { id: DeviceId; name: string; y: number }) {
  const select = useApp((state) => state.select)
  const setHovered = useApp((state) => state.setHovered)
  const hovered = useApp((state) => state.hovered === id)
  const pin = usePin(EDGE, y, 0.05)
  return (
    <button
      ref={pin}
      type="button"
      className="callout"
      data-hovered={hovered}
      onClick={() => {
        setHovered(null)
        select(id)
      }}
      onPointerEnter={() => setHovered(id)}
      onPointerLeave={() => setHovered(null)}
    >
      {name}
    </button>
  )
}

/** Name above the device under the pointer. */
function Tag({ name, y }: { name: string; y: number }) {
  const pin = usePin(0, y, 0.1)
  return (
    <span ref={pin} className="tag">
      {name}
    </span>
  )
}

/** Names of the devices, each at the end of a line that starts at the rack. Without them or next to a page, pointing at a device shows its name. */
export function Callouts() {
  const wanted = useApp((state) => state.signs)
  const hovered = useApp((state) => state.hovered)
  const { locked, selected, beside, closeUp } = useSelection()
  const known = useTelemetry(({ ready, problem }) => ready || problem !== null)
  const drawn = useConsoleScreen((state) => state.ready)
  const { heights } = useRackPlan()
  const names = useNames()
  if (!drawn || !known || locked || closeUp) return null
  if (wanted && !beside) {
    return names.map(([id, name]) => <Callout key={id} id={id} name={name} y={heights[id] + sizeOf(id).height / 2} />)
  }
  return names
    .filter(([id]) => id === hovered && id !== selected)
    .map(([id, name]) => <Tag key={id} name={name} y={heights[id] + sizeOf(id).height} />)
}
