import { useMemo } from 'react'
import type { Container, Machine, NasStatus, Telemetry } from '../../../data/types'
import { nasItemKey, useControl } from '../../../state/control'
import { findNas, kindOf, TRUENAS, useNas, useNasId, useNasSystem } from '../../../state/nas'
import { deviceOfPage, isNas, openNasItem, openSettings } from '../../../state/route'
import { useIsOwner } from '../../../state/session'
import { useTelemetry } from '../../../state/telemetry'
import { useAttention } from '../../../state/useAttention'
import { AppIcon } from '../../AppIcon'
import { AttentionList } from '../../Attention'
import { ago, bytes, count, duration, megabits, PENDING_LABEL, percent } from '../../format'
import { Facts } from '../../Facts'
import { UpdateIcon } from '../../icons'
import { Meter } from '../../Meter'
import { RecordedChart, RecordingToolbar } from '../../RecordedChart'
import { useRecording } from '../../useRecording'
import { iconOf, nameOf, newerOf } from './nasItem'
import { NasItemDialog } from './NasItemDialog'

/** More links would make the card taller than its neighbours. */
const LINKS_ON_CARD = 4

function CardLinks({ links }: { links: { name: string; url: string }[] }) {
  return links.slice(0, LINKS_ON_CARD).map(({ name, url }, index) => (
    <a key={index} href={url} target="_blank" rel="noopener noreferrer">
      {name}
    </a>
  ))
}

function ContainerCard({ container }: { container: Container }) {
  const item = { server: useNasId(), kind: 'container' as const, name: container.name }
  const pending = useControl((state) => state.pending[nasItemKey(item)])
  const { image, version, apps, links, running, health, status, cpu, memory } = container
  const update = newerOf(container)
  const shown = nameOf(container)
  const picture = <AppIcon icon={iconOf(container)} fallback="container" />
  const open = !running ? [] : apps?.length ? apps : links.map(({ port, url }) => ({ name: String(port), url }))
  return (
    <li className="card service-card" data-running={running} data-attention={health === 'failed' || health === 'warning'}>
      <header>
        {open.length > 0 ? (
          <a href={open[0].url} target="_blank" rel="noopener noreferrer" aria-label={`Open ${shown}`} data-tip={`Open ${shown}`}>
            {picture}
          </a>
        ) : (
          picture
        )}
        <div>
          <strong>
            <button type="button" aria-haspopup="dialog" onClick={() => openNasItem(item)}>
              {shown}
            </button>
          </strong>
          <small>{version ? `Version ${version}` : image.replace(/^.*\//, '').replace(/@.*/, '')}</small>
        </div>
        {update && (
          <span className="new-version">
            <UpdateIcon />
            <span className="visually-hidden">Update available:</span>
            {update.version || 'Update'}
          </span>
        )}
      </header>
      <p className="status" data-status={pending ? 'warning' : health}>
        {pending ? PENDING_LABEL[pending] : status}
      </p>
      {running && cpu !== null && <Meter label="CPU" value={percent(cpu)} ratio={cpu} />}
      {(memory !== null || open.length > 0) && running && (
        <footer>
          <span>{memory !== null && bytes(memory)}</span>
          <CardLinks links={open} />
        </footer>
      )}
    </li>
  )
}

function MachineCard({ machine }: { machine: Machine }) {
  const { name, kind, running, state, cores, cpu, memoryUsed, memoryTotal, apps = [] } = machine
  const item = { server: useNasId(), kind, name }
  const pending = useControl((store) => store.pending[nasItemKey(item)])
  return (
    <li className="card service-card" data-running={running}>
      <header>
        <AppIcon icon={iconOf(machine)} fallback="machine" />
        <div>
          <strong>
            <button type="button" aria-haspopup="dialog" onClick={() => openNasItem(item)}>
              {nameOf(machine)}
            </button>
          </strong>
          <small>
            {kind.toUpperCase()}, {cores} {cores === 1 ? 'core' : 'cores'}, {bytes(memoryTotal)}
          </small>
        </div>
      </header>
      {running && !pending ? (
        <>
          {cpu !== null && <Meter label="CPU" value={percent(cpu)} ratio={cpu} />}
          {memoryUsed > 0 && <Meter label="Memory" value={bytes(memoryUsed)} ratio={memoryUsed / (memoryTotal || 1)} limits={[1.1, 1.2]} />}
          {cpu === null && memoryUsed === 0 && (
            <p className="status" data-status="ok">
              Running
            </p>
          )}
          {apps.length > 0 && (
            <footer>
              <CardLinks links={apps} />
            </footer>
          )}
        </>
      ) : (
        <p className="status" data-status={pending ? 'warning' : 'unknown'}>
          {pending ? PENDING_LABEL[pending] : state.charAt(0).toUpperCase() + state.slice(1)}
        </p>
      )}
    </li>
  )
}

const running = (items: { running: boolean }[]) => `${items.filter((item) => item.running).length} of ${items.length} running`

export function NasOverview() {
  const id = useNasId()
  const nas = useNas()
  const owner = useIsOwner()
  const system = useNasSystem()
  const recording = useRecording(id)
  const [processor, received, sent] = useMemo(
    () => (['cpu', 'received', 'sent'] as const).map((value: keyof Pick<NasStatus, 'cpu' | 'received' | 'sent'>) => (telemetry: Telemetry) => findNas(telemetry, id)?.[value] ?? null),
    [id],
  )
  const outdated = useTelemetry(({ past }) => !past) && nas.outdated && !nas.problem
  const updates = nas.containers.filter(newerOf).length
  const attention = useAttention().filter((item) => deviceOfPage(item.page) === id && item.id !== id)
  const containers = nas.containers.length > 0 && (
    <section>
      <div className="section-title">
        <h3>{system === TRUENAS ? 'Apps' : 'Docker'}</h3>
        <p>
          {running(nas.containers)}
          {updates > 0 && `, ${updates} ${updates === 1 ? 'update' : 'updates'}`}
        </p>
      </div>
      <ul className="bays">
        {nas.containers.map((container) => (
          <ContainerCard key={container.id} container={container} />
        ))}
      </ul>
    </section>
  )
  return (
    <>
      {attention.length > 0 && (
        <section aria-label="Needs attention">
          <AttentionList items={attention} />
        </section>
      )}
      {outdated && owner && (
        <p className="settings-hint">
          There is a newer program for your {kindOf(id)}.{' '}
          <button type="button" className="quiet" onClick={() => openSettings(isNas(id) ? 'nas' : 'docker')}>
            Show the commands
          </button>
        </p>
      )}
      {/* They are what a Docker server is there for. */}
      {!isNas(id) && containers}
      <RecordingToolbar recording={recording} />
      <div className="halves">
        <div className="card">
          <RecordedChart recording={recording} value="cpu" label="Processor" read={processor} format={percent} max={1} />
        </div>
        <div className="card">
          <RecordedChart recording={recording} value="received" label="Received" read={received} format={megabits} />
        </div>
        <div className="card">
          <RecordedChart recording={recording} value="sent" label="Sent" read={sent} format={megabits} />
        </div>
        <div className="card stack">
          <Meter label={`Storage, ${bytes(nas.used)} of ${bytes(nas.capacity)}`} value={percent(nas.used / (nas.capacity || 1))} ratio={nas.used / (nas.capacity || 1)} />
          <Meter
            label={`Memory, ${bytes(nas.memoryUsed)} of ${bytes(nas.memoryTotal)}`}
            value={percent(nas.memoryUsed / (nas.memoryTotal || 1))}
            ratio={nas.memoryUsed / (nas.memoryTotal || 1)}
          />
          <Facts
            items={[
              ['Uptime', duration(nas.uptime)],
              ['Machines', nas.backups ? count(nas.backups.machines) : null],
              ['Backups', nas.backups ? count(nas.backups.count) : null],
              ['Latest backup', nas.backups ? (nas.backups.newest === null ? 'None' : ago(nas.backups.newest)) : null],
            ]}
          />
        </div>
      </div>
      {isNas(id) && containers}
      {nas.machines.length > 0 && (
        <section>
          <div className="section-title">
            <h3>Virtual machines</h3>
            <p>{running(nas.machines)}</p>
          </div>
          <ul className="bays">
            {nas.machines.map((machine) => (
              <MachineCard key={`${machine.kind} ${machine.name}`} machine={machine} />
            ))}
          </ul>
        </section>
      )}
      <NasItemDialog />
    </>
  )
}
