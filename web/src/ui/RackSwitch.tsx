import { useEffect } from 'react'
import { useRackRow } from '../scene/rackLayout'
import { useNearRack, useRackInView } from '../scene/rackView'
import { useApp } from '../state/app'
import { Segments } from './Segments'

const RACKS = [
  { id: '0', name: 'Rack 1' },
  { id: '1', name: 'Rack 2' },
]

/** Goes from one rack to the other when the window has room for only one of them. */
export function RackSwitch() {
  const { racks, places } = useRackRow()
  const inView = useRackInView()
  const { selected, panel } = useApp()
  const opened = selected && places[selected]?.rack

  // The rack stays in view after the page of a device in it is closed.
  useEffect(() => {
    if (typeof opened === 'number') useNearRack.setState({ rack: opened })
  }, [opened])

  if (racks.length === 1 || inView === null || selected || panel) return null
  return (
    <div className="rack-switch">
      <Segments label="Rack" options={RACKS} value={String(inView)} onChange={(rack) => useNearRack.setState({ rack: Number(rack) })} />
    </div>
  )
}
