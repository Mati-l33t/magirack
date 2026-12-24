import { useEffect, useState } from 'react'
import type { Container, Machine, NasItem, Telemetry } from '../../../data/types'
import { useApp } from '../../../state/app'
import { findNasItem, nasItemKey, powerNasItem, useControl } from '../../../state/control'
import { closePopup } from '../../../state/route'
import { useTelemetry } from '../../../state/telemetry'
import { AppIcon, AppLinks } from '../../AppIcon'
import { Facts } from '../../Facts'
import { PENDING_LABEL, bytes, count, date, percent } from '../../format'
import { CloseIcon, EditIcon } from '../../icons'
import { PowerControls, PowerOff, PowerProblem } from '../../PowerControls'
import { LiveChart } from '../../TrendChart'
import { Window } from '../../Window'
import { AppUpdate } from './AppUpdate'
import { appsOf, fallbackOf, iconOf, isContainer, nameOf } from './nasItem'
import { NasItemEditor } from './NasItemEditor'

const factsOf = (entry: Container | Machine): [label: string, value: string | null][] =>
  isContainer(entry)
    ? [
        ['Version', entry.version || null],
        ['Built', entry.created ? date(entry.created) : null],
        ['Image', entry.image],
        ['Project', entry.project],
        ['State', entry.status],
        ['ID', entry.id],
      ]
    : [
        ['CPU cores', count(entry.cores)],
        ['Memory', bytes(entry.memoryTotal)],
        ['State', entry.state.charAt(0).toUpperCase() + entry.state.slice(1)],
      ]

function ItemWindow({ item, entry }: { item: NasItem; entry: Container | Machine }) {
  const target = nasItemKey(item)
  const pending = useControl((state) => state.pending[target])
  const controllable = useTelemetry((state) => state.current.control.nas)
  const past = useTelemetry((state) => state.past)
  const { name, title, running } = entry
  const [editing, setEditing] = useState(false)
  const cpu = (telemetry: Telemetry) => findNasItem(telemetry, item)?.cpu ?? null
  const memory = (telemetry: Telemetry) => {
    const found = findNasItem(telemetry, item)
    if (!found) return null
    return isContainer(found) ? found.memory : found.memoryUsed
  }
  const kind = isContainer(entry) ? 'Docker container' : entry.kind === 'vm' ? 'Virtual machine' : 'LXC'

  return (
    <Window labelledBy="item-name" compact onClose={closePopup} onCancel={editing ? () => setEditing(false) : closePopup} sticky={editing}>
      <header>
        <AppIcon icon={iconOf(entry)} fallback={fallbackOf(entry)} />
        <div className="guest-heading">
          <h2 id="item-name" tabIndex={-1}>{nameOf(entry)}</h2>
          <p>
            {title ? `${name} ${isContainer(entry) ? 'in Docker' : 'on the NAS'}` : kind}
            <span className="power-state" data-state={pending ? 'pending' : running ? 'running' : 'stopped'} role="status">
              {pending ? PENDING_LABEL[pending] : running ? 'Running' : 'Stopped'}
            </span>
          </p>
        </div>
        {!editing && !past && (
          <button type="button" className="button edit-button" onClick={() => setEditing(true)}>
            <EditIcon />
            Edit
          </button>
        )}
        <button type="button" className="icon-button" aria-label="Close" onClick={closePopup}>
          <CloseIcon />
        </button>
        {!editing && running && <AppLinks apps={appsOf(entry)} />}
        {!editing && <PowerProblem target={target} />}
      </header>
      {editing ? (
        <NasItemEditor item={item} entry={entry} onDone={() => setEditing(false)} />
      ) : (
        <>
          {controllable ? (
            <PowerControls
              target={target}
              name={nameOf(entry)}
              running={running}
              container={item.kind === 'container'}
              onRun={(action) => powerNasItem(item, action)}
            />
          ) : (
            <PowerOff section="openmediavault" />
          )}
          <div className="tab-panel">
            <div className="guest-overview">
              {isContainer(entry) && <AppUpdate container={entry} />}
              {running && (
                <div className="halves">
                  <div className="card">
                    <LiveChart label="Processor" read={cpu} format={percent} max={1} />
                  </div>
                  <div className="card">
                    <LiveChart label="Memory" read={memory} format={bytes} />
                  </div>
                </div>
              )}
              <Facts items={factsOf(entry)} />
            </div>
          </div>
        </>
      )}
    </Window>
  )
}

/** Popup for the container or virtual machine in the address. */
export function NasItemDialog() {
  const item = useApp((state) => state.nasItem)
  const entry = useTelemetry((state) => (item ? findNasItem(state.current, item) : undefined))
  const known = useTelemetry((state) => Boolean(state.current.nas?.name))
  const missing = item !== null && known && !entry

  useEffect(() => {
    if (missing) closePopup()
  }, [missing])

  return item && entry ? <ItemWindow key={nasItemKey(item)} item={item} entry={entry} /> : null
}
