import { useCallback } from 'react'
import type { CSSProperties, ReactNode } from 'react'
import { EMPTY_HOST } from '../../data/empty'
import type { DockerId, NasId, NeighbourId, ServerId, Telemetry } from '../../data/types'
import { useApp } from '../../state/app'
import { findHost } from '../../state/hosts'
import { findNas } from '../../state/nas'
import { isBox, isDocker, isNas, isServer, serverOf } from '../../state/route'
import { useTelemetry } from '../../state/telemetry'
import { Facts } from '../Facts'
import { bytes, count, megabits, percent, span, volts, watts } from '../format'
import { HeatMeter, Meter } from '../Meter'
import { linkClass, physicalOrder } from '../ports'
import { Socket } from '../Socket'
import { LiveChart } from '../TrendChart'
import { busiestPort } from './devices'
import type { BoardDevice } from './devices'
import { ContainerTiles, DiskTiles, FileSystems, GuestTiles } from './Tiles'
import { useRoom } from './useRoom'

const download = ({ firewall }: Telemetry) => firewall?.download ?? null
const upsPower = ({ ups }: Telemetry) => ups?.power ?? null
const upsLoad = ({ ups }: Telemetry) => ups?.load ?? null
/** A full battery is good. */
const NO_LIMITS: [number, number] = [2, 2]
const ROOM = ['full', 'some', 'little']
/** More ports than this leave no room for their numbers. */
const NUMBERED_PORTS = 28

function Server({ id }: { id: ServerId }) {
  const hostId = serverOf(id)
  const host = useTelemetry(({ current }) => findHost(current, hostId)) ?? EMPTY_HOST
  const processor = useCallback((telemetry: Telemetry) => {
    const found = findHost(telemetry, hostId)
    return found && !found.problem ? found.cpu : null
  }, [hostId])
  const memory = host.memoryUsed / (host.memoryTotal || 1)
  const hottest = Math.max(...host.cpuTemperatures)
  return (
    <>
      <LiveChart label="Processor" read={processor} format={percent} max={1} />
      <GuestTiles host={host} />
      <div className="board-row">
        <Meter label="Memory" value={percent(memory)} ratio={memory} />
        {host.cpuTemperatures.length > 0 && (
          <HeatMeter label="Hottest CPU" temperature={hottest} />
        )}
        {host.power !== null && <Facts items={[['Power', `${count(host.power)} W`]]} />}
      </div>
    </>
  )
}

function Docker({ id }: { id: DockerId }) {
  const docker = useTelemetry(({ current }) => findNas(current, id))
  const processor = useCallback((telemetry: Telemetry) => {
    const found = findNas(telemetry, id)
    return found && !found.problem ? found.cpu : null
  }, [id])
  if (!docker) return null
  const { containers, memoryUsed, memoryTotal, used, capacity } = docker
  return (
    <>
      <LiveChart label="Processor" read={processor} format={percent} max={1} />
      <ContainerTiles server={id} containers={containers} />
      <div className="board-row">
        {memoryTotal > 0 && <Meter label="Memory" value={percent(memoryUsed / memoryTotal)} ratio={memoryUsed / memoryTotal} />}
        {capacity > 0 && <Meter label="Storage" value={percent(used / capacity)} ratio={used / capacity} limits={[0.85, 0.95]} />}
      </div>
    </>
  )
}

function Nas({ id }: { id: NasId }) {
  const nas = useTelemetry(({ current }) => findNas(current, id))
  const traffic = useCallback((telemetry: Telemetry) => {
    const found = findNas(telemetry, id)
    return found && found.received !== null && found.sent !== null ? found.received + found.sent : null
  }, [id])
  if (!nas) return null
  const { used, capacity, disks, fileSystems, containers, cpu, memoryUsed, memoryTotal } = nas
  return (
    <>
      {capacity > 0 && (
        <Meter label={`${bytes(capacity - used)} free`} value={percent(used / capacity)} ratio={used / capacity} limits={[0.85, 0.95]} />
      )}
      {disks.length > 0 && <DiskTiles disks={disks} />}
      <FileSystems systems={fileSystems} disks={disks} />
      {containers.length > 0 && <ContainerTiles server={id} containers={containers} />}
      <LiveChart label="Network traffic" read={traffic} format={megabits} />
      <div className="board-row">
        {cpu !== null && <Meter label="Processor" value={percent(cpu)} ratio={cpu} />}
        {memoryTotal > 0 && <Meter label="Memory" value={percent(memoryUsed / memoryTotal)} ratio={memoryUsed / memoryTotal} />}
      </div>
    </>
  )
}

function Firewall() {
  const firewall = useTelemetry((state) => state.current.firewall)
  if (!firewall) return null
  const { upload, blockedPerMinute, states, cpu, memoryUsed, memoryTotal } = firewall
  return (
    <>
      <LiveChart label="Download" read={download} format={megabits} />
      <div className="board-row">
        <Facts
          items={[
            ['Upload', upload === null ? null : megabits(upload)],
            ['Blocked per minute', blockedPerMinute === null ? null : count(Math.round(blockedPerMinute))],
            ['Open connections', count(states)],
          ]}
        />
      </div>
      <div className="board-row">
        {cpu !== null && <Meter label="Processor" value={percent(cpu)} ratio={cpu} />}
        {memoryUsed !== null && memoryTotal !== null && <Meter label="Memory" value={percent(memoryUsed / memoryTotal)} ratio={memoryUsed / memoryTotal} />}
      </div>
    </>
  )
}

function Switch() {
  const network = useTelemetry((state) => state.current.switch)
  if (!network) return null
  const { ports, powerUsed } = network
  return (
    <>
      <div className="board-ports" data-numbered={ports.length <= NUMBERED_PORTS}>
        {[...ports].sort(physicalOrder).map((port) => (
          <span key={port.number} className="port" data-link={linkClass(port)}>
            <Socket kind={port.kind} linked={port.speed !== null} />
            <span>{port.number}</span>
          </span>
        ))}
      </div>
      <div className="board-row">
        <Facts
          items={[
            ['Busiest port', busiestPort(ports)],
            ['PoE power', powerUsed === null ? null : `${count(powerUsed)} W`],
          ]}
        />
      </div>
    </>
  )
}

function Ups() {
  const ups = useTelemetry((state) => state.current.ups)
  if (!ups) return null
  const { charge, load, power, voltage, runtime } = ups
  return (
    <>
      {power !== null ? <LiveChart label="Power" read={upsPower} format={watts} /> : load !== null && <LiveChart label="Load" read={upsLoad} format={percent} />}
      {charge !== null && <Meter label="Battery" value={percent(charge)} ratio={charge} limits={NO_LIMITS} />}
      <div className="board-row">
        <Facts
          items={[
            ['Load', load === null || power === null ? null : percent(load)],
            ['Mains', voltage === null ? null : volts(voltage)],
            ['Time left', runtime === null ? null : span(runtime)],
          ]}
        />
      </div>
    </>
  )
}

const BODIES: Record<NeighbourId, () => ReactNode> = { firewall: Firewall, switch: Switch, ups: Ups }

/** Fills the page evenly: two by two, or in wide rows. */
const columnsFor = (cards: number) => (cards <= 3 ? cards : cards === 4 ? 2 : cards <= 6 ? 3 : Math.ceil(cards / 2))

function Card({ device: { id, name, summary, level, state, silent } }: { device: BoardDevice }) {
  const select = useApp((app) => app.select)
  const items = useTelemetry(({ current }) => {
    if (isServer(id)) return findHost(current, serverOf(id))?.guests.length ?? 0
    const box = isBox(id) ? findNas(current, id) : undefined
    if (!box) return 0
    return isDocker(id) ? box.containers.length : box.disks.length + box.fileSystems.length + box.containers.length
  })
  const card = useRoom<HTMLElement>(items, ROOM)
  const Neighbour = isServer(id) || isBox(id) ? null : BODIES[id]
  return (
    <article ref={card} className="board-card" data-device={id.split('/')[0]} data-silent={silent} onClick={() => select(id)}>
      <header>
        <h3>
          <button type="button">{name}</button>
        </h3>
        <span className="status" data-status={level}>
          {state}
        </span>
        <p>{summary}</p>
      </header>
      {isServer(id) && <Server id={id} />}
      {isDocker(id) && <Docker id={id} />}
      {isNas(id) && <Nas id={id} />}
      {Neighbour && <Neighbour />}
    </article>
  )
}

/** One card for each device. */
export function AllServers({ devices }: { devices: BoardDevice[] }) {
  const several = devices.filter(({ id }) => isServer(id) || isDocker(id)).length > 1
  return (
    <div className="board-cards" data-several={several} style={{ '--columns': columnsFor(devices.length) } as CSSProperties}>
      {devices.map((device) => (
        <Card key={device.id} device={device} />
      ))}
    </div>
  )
}
