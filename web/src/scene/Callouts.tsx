import { useApp } from '../state/app'
import type { DeviceId } from '../state/app'
import { useConsoleScreen } from '../state/consoleScreen'
import { useTelemetry } from '../state/telemetry'
import layout from './layout.json'
import { usePin } from './pins'
import { sizeOf, useRackRow } from './rackLayout'
import { useRackInView } from './rackView'
import { useNames } from './useNames'
import { useSelection } from './useSelection'

const { innerWidth, postWidth } = layout.rack
const EDGE = innerWidth / 2 + postWidth - 0.05

function Callout({ id, name, x, y, left }: { id: DeviceId; name: string; x: number; y: number; left: boolean }) {
  const select = useApp((state) => state.select)
  const setHovered = useApp((state) => state.setHovered)
  const hovered = useApp((state) => state.hovered === id)
  const pin = usePin(x + (left ? -EDGE : EDGE), y, 0.05)
  return (
    <button
      ref={pin}
      type="button"
      className="callout"
      data-hovered={hovered}
      data-side={left ? 'left' : 'right'}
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
function Tag({ name, x, y }: { name: string; x: number; y: number }) {
  const pin = usePin(x, y, 0.1)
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
  const { racks, places } = useRackRow()
  const inView = useRackInView()
  const names = useNames()
  if (!drawn || !known || locked || closeUp) return null
  if (wanted && !beside) {
    return names.map(([id, name]) => {
      const place = places[id]
      if (!place || (inView !== null && inView !== place.rack)) return null
      return <Callout key={id} id={id} name={name} x={place.x} y={place.y + sizeOf(id).height / 2} left={racks.length > 1 && place.rack === 0} />
    })
  }
  return names
    .filter(([id]) => id === hovered && id !== selected)
    .map(([id, name]) => <Tag key={id} name={name} x={places[id]?.x ?? 0} y={(places[id]?.y ?? 0) + sizeOf(id).height} />)
}
