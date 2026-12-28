import { useEffect, useState } from 'react'
import { source } from '../../../data/source'
import type { Container, Machine, NasItem, Telemetry } from '../../../data/types'
import { useApp } from '../../../state/app'
import { findNasItem, nasItemKey, powerNasItem, useControl } from '../../../state/control'
import { kindOf, TRUENAS, useNas, useNasId, useNasSystem } from '../../../state/nas'
import { closePopup, isNas } from '../../../state/route'
import { useIsOwner } from '../../../state/session'
import { useTelemetry } from '../../../state/telemetry'
import { AppIcon, AppLinks } from '../../AppIcon'
import { Facts } from '../../Facts'
import { PENDING_LABEL, bytes, count, date, percent } from '../../format'
import { CloseIcon, EditIcon } from '../../icons'
import { LogView } from '../../LogView'
import { PowerControls, PowerOff, PowerProblem } from '../../PowerControls'
import { LiveChart } from '../../TrendChart'
import { Window } from '../../Window'
import { WindowTabs } from '../../WindowTabs'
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

type Tab = 'overview' | 'logs'

const TABS: { id: Tab; name: string }[] = [
  { id: 'overview', name: 'Overview' },
  { id: 'logs', name: 'Logs' },
]

function ItemWindow({ item, entry }: { item: NasItem; entry: Container | Machine }) {
  const target = nasItemKey(item)
  const system = useNasSystem()
  const pending = useControl((state) => state.pending[target])
  const id = useNasId()
  const past = useTelemetry((state) => state.past)
  const { name, title, running } = entry
  const [editing, setEditing] = useState(false)
  const [tab, setTab] = useState<Tab>('overview')
  const { appLogs, control } = useNas()
  const owner = useIsOwner()
  const hasLogs = owner && !past && item.kind === 'container' && Boolean(appLogs)
  const cpu = (telemetry: Telemetry) => findNasItem(telemetry, item)?.cpu ?? null
  const memory = (telemetry: Telemetry) => {
    const found = findNasItem(telemetry, item)
    if (!found) return null
    return isContainer(found) ? found.memory : found.memoryUsed
  }
  const place = !isContainer(entry) ? `on the ${kindOf(id)}` : system === TRUENAS ? 'in TrueNAS' : 'in Docker'
  const kind = isContainer(entry) ? (system === TRUENAS ? 'App' : 'Docker container') : entry.kind === 'vm' ? 'Virtual machine' : 'LXC'

  const overview = (
    <div className="guest-overview">
      {isContainer(entry) && <AppUpdate container={entry} />}
      {running && (isContainer(entry) || entry.cpu !== null) && (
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
  )

  return (
    <Window labelledBy="item-name" compact={!hasLogs} onClose={closePopup} onCancel={editing ? () => setEditing(false) : closePopup} sticky={editing}>
      <header>
        <AppIcon icon={iconOf(entry)} fallback={fallbackOf(entry)} />
        <div className="guest-heading">
          <h2 id="item-name" tabIndex={-1}>{nameOf(entry)}</h2>
          <p>
            {title ? `${name} ${place}` : kind}
            <span className="power-state" data-state={pending ? 'pending' : running ? 'running' : 'stopped'} role="status">
              {pending ? PENDING_LABEL[pending] : running ? 'Running' : 'Stopped'}
            </span>
          </p>
        </div>
        {owner && !editing && !past && (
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
          {!owner ? null : control ? (
            <PowerControls
              target={target}
              name={nameOf(entry)}
              running={running}
              container={item.kind === 'container'}
              onRun={(action) => powerNasItem(item, action)}
            />
          ) : (
            <PowerOff section={isNas(id) ? 'nas' : 'docker'} />
          )}
          {hasLogs ? (
            <WindowTabs label={nameOf(entry)} tabs={TABS} tab={tab} onTab={setTab}>
              {tab === 'overview' ? (
                overview
              ) : (
                <LogView id={target} label={`Log of ${nameOf(entry)}`} load={(query) => source.appLog(item, query)} />
              )}
            </WindowTabs>
          ) : (
            <div className="tab-panel">{overview}</div>
          )}
        </>
      )}
    </Window>
  )
}

/** Popup for the container or virtual machine in the address. */
export function NasItemDialog() {
  const item = useApp((state) => state.nasItem)
  const entry = useTelemetry((state) => (item ? findNasItem(state.current, item) : undefined))
  const missing = item !== null && !entry

  useEffect(() => {
    if (missing) closePopup()
  }, [missing])

  return item && entry ? <ItemWindow key={nasItemKey(item)} item={item} entry={entry} /> : null
}
