import { useState } from 'react'
import type { CSSProperties } from 'react'
import { EMPTY_HOST } from '../../data/empty'
import type { DeviceId } from '../../data/types'
import { useApp } from '../../state/app'
import { findHost } from '../../state/hosts'
import { findNas } from '../../state/nas'
import { isBox, isNas, isServer, serverOf } from '../../state/route'
import { useTelemetry } from '../../state/telemetry'
import { AttentionList } from '../Attention'
import { Facts } from '../Facts'
import { megabits, percent } from '../format'
import { CloseIcon } from '../icons'
import { Meter } from '../Meter'
import type { BoardDevice } from './devices'
import { ContainerTiles, DiskTiles, FileSystems, GuestTiles } from './Tiles'
import { useRoom } from './useRoom'

const ROOM = ['full', 'low-disks', 'small-disks', 'small-guests', 'little']
/** Traffic in Mbit/s from which a line is drawn thicker and moves faster. */
const FLOW_STEPS = [0.001, 10, 100, 400]
const flowLevel = (traffic: number | null) => FLOW_STEPS.filter((step) => (traffic ?? 0) >= step).length

/** Line in a box of 100 by 100, stretched to the space it gets. */
function Flow({ path, traffic, className }: { path: string; traffic: number | null; className?: string }) {
  return (
    <svg className={`flow ${className ?? ''}`} data-flow={flowLevel(traffic)} viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
      <path d={path} />
      <path d={path} />
    </svg>
  )
}

interface NodeProps {
  device: BoardDevice
  selected: boolean
  onSelect: (id: DeviceId) => void
}

function Node({ device: { id, name, load, level, state, traffic }, selected, onSelect }: NodeProps) {
  return (
    <button type="button" className="map-node" data-level={level} aria-pressed={selected} onClick={() => onSelect(id)}>
      <span className="status" data-status={level}>
        {name}
        <span className="visually-hidden">, {state}</span>
      </span>
      <small>{load}</small>
      {traffic !== null && <small className="map-traffic">{megabits(traffic)}</small>}
    </button>
  )
}

function Details({ device: { id, name, state, level, problems, facts }, onClose }: { device: BoardDevice; onClose: () => void }) {
  const select = useApp((app) => app.select)
  return (
    <aside className="map-details" aria-label={name}>
      <header>
        <h3>{name}</h3>
        <button type="button" className="icon-button" aria-label="Close" onClick={onClose}>
          <CloseIcon />
        </button>
      </header>
      {problems.length > 0 ? (
        <AttentionList items={problems} />
      ) : (
        <p className="status" data-status={level}>
          {state}
        </p>
      )}
      <Facts items={facts} />
      <button type="button" className="button primary" onClick={() => select(id)}>
        Open page
      </button>
    </aside>
  )
}

/** What is on a server. */
function Contents({ id }: { id: DeviceId }) {
  const current = useTelemetry((state) => state.current)
  if (isServer(id)) return <GuestTiles host={findHost(current, serverOf(id)) ?? EMPTY_HOST} />
  const nas = isBox(id) ? findNas(current, id) : undefined
  if (!isBox(id) || !nas) return null
  const { disks, fileSystems, containers, cpu, memoryUsed, memoryTotal } = nas
  return (
    <div className="map-nas">
      {isNas(id) && <DiskTiles disks={disks} />}
      {isNas(id) && <FileSystems systems={fileSystems} disks={disks} />}
      <ContainerTiles server={id} containers={containers} />
      <div className="board-row">
        {cpu !== null && <Meter label="Processor" value={percent(cpu)} ratio={cpu} />}
        {memoryTotal > 0 && <Meter label="Memory" value={percent(memoryUsed / memoryTotal)} ratio={memoryUsed / memoryTotal} />}
      </div>
    </div>
  )
}

/** How the devices are connected, and where the traffic is. */
export function LiveMap({ devices }: { devices: BoardDevice[] }) {
  const current = useTelemetry((state) => state.current)
  const { hosts, nasServers, dockers } = current
  const [opened, setOpened] = useState<DeviceId | null>(null)
  const map = useRoom<HTMLDivElement>(
    hosts.reduce((total, { guests }) => total + guests.length, 0) +
      dockers.reduce((total, { containers }) => total + containers.length, 0) +
      nasServers.reduce((total, { disks, fileSystems, containers }) => total + disks.length + fileSystems.length + containers.length, 0),
    ROOM,
  )
  const details = devices.find(({ id }) => id === opened)
  const toggle = (id: DeviceId) => setOpened(id === opened ? null : id)

  const trunk = (['firewall', 'switch'] as const).flatMap((id) => devices.find((device) => device.id === id) ?? [])
  const branches = devices.filter(({ id }) => isServer(id) || isBox(id))
  const internet = trunk.find(({ id }) => id === 'firewall')
  const ups = devices.find(({ id }) => id === 'ups')
  const center = (index: number) => ((index + 0.5) / branches.length) * 100

  return (
    <div ref={map} className="map" style={{ '--branches': branches.length } as CSSProperties}>
      <div className="map-trunk">
        <p>
          <strong>{internet ? 'Internet' : 'Network'}</strong>
          {internet?.traffic != null && (
            <small>
              {internet.facts
                .slice(0, 2)
                .filter(([, value]) => value)
                .map(([label, value]) => `${label} ${value}`)
                .join(', ')}
            </small>
          )}
        </p>
        {trunk.map((device) => (
          <div key={device.id}>
            <Flow path="M50 0V100" traffic={device.traffic} />
            <Node device={device} selected={device.id === opened} onSelect={toggle} />
          </div>
        ))}
      </div>

      {ups && (
        <div className="map-power">
          <Node device={ups} selected={ups.id === opened} onSelect={toggle} />
        </div>
      )}

      <div className="map-fan">
        {branches.map(({ id, traffic }, index) => (
          <Flow key={id} path={`M50 0C50 60 ${center(index)} 40 ${center(index)} 100`} traffic={traffic} />
        ))}
        {branches.map(
          ({ id, traffic }, index) =>
            traffic !== null && (
              <span key={id} style={{ left: `${(50 + center(index)) / 2}%` }}>
                {megabits(traffic)}
              </span>
            ),
        )}
      </div>

      <div className="map-branches">
        {branches.map((device, index) => (
          <section key={device.id}>
            <div className="map-gutter">
              <Flow path="M50 0V50Q50 100 100 100" traffic={device.traffic} />
              {index < branches.length - 1 && <i />}
            </div>
            <Node device={device} selected={device.id === opened} onSelect={toggle} />
            <Contents id={device.id} />
          </section>
        ))}
      </div>

      <ul className="map-legend">
        <li>
          <i className="tile" data-state="ok" />
          Running
        </li>
        <li>
          <i className="tile" data-state="off" />
          Off
        </li>
        <li>
          <i className="tile" data-state="warning" />
          Needs attention
        </li>
        {nasServers.length > 0 && <li>Disks fill up with used space</li>}
        <li>Thicker lines carry more traffic</li>
      </ul>
      {details && <Details device={details} onClose={() => setOpened(null)} />}
    </div>
  )
}
