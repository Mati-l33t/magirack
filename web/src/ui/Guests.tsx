import { useMemo, useState } from 'react'
import type { CSSProperties } from 'react'
import type { Guest } from '../data/types'
import { useApp } from '../state/app'
import { guestTarget, useControl } from '../state/control'
import { findHost, useHost } from '../state/hosts'
import { useTelemetry } from '../state/telemetry'
import { bytes, count, PENDING_LABEL, percent } from './format'
import { AppLinks } from './AppIcon'
import { Meter } from './Meter'
import { SearchField } from './SearchField'
import { Select } from './Select'

type Filter = 'all' | 'vm' | 'lxc' | 'stopped'
type Order = 'name' | 'id' | 'cpu' | 'memory'

const FILTERS: { id: Filter; name: string; matches: (guest: Guest) => boolean }[] = [
  { id: 'all', name: 'All', matches: () => true },
  { id: 'vm', name: 'VM', matches: (guest) => guest.kind === 'vm' },
  { id: 'lxc', name: 'LXC', matches: (guest) => guest.kind === 'lxc' },
  { id: 'stopped', name: 'Stopped', matches: (guest) => !guest.running },
]

const ORDERS: { id: Order; name: string }[] = [
  { id: 'id', name: 'ID' },
  { id: 'name', name: 'Name' },
  { id: 'cpu', name: 'CPU load' },
  { id: 'memory', name: 'Memory' },
]

const COMPARE: Record<Order, (load: Map<string, number>) => (a: Guest, b: Guest) => number> = {
  name: () => (a, b) => a.name.localeCompare(b.name),
  id: () => (a, b) => a.id - b.id,
  cpu: (load) => (a, b) => (load.get(b.key) ?? 0) - (load.get(a.key) ?? 0),
  memory: () => (a, b) => b.memoryUsed - a.memoryUsed,
}

/** More icons would leave no room for the name. */
const APPS_ON_CARD = 3

function GuestCard({ host, guest }: { host: string; guest: Guest }) {
  const apps = guest.apps.slice(0, APPS_ON_CARD)
  const openGuest = useApp((state) => state.openGuest)
  const pending = useControl((state) => state.pending[guestTarget(guest.key)])
  return (
    <li className="card guest" data-running={guest.running} style={{ '--apps': apps.length } as CSSProperties}>
      <button type="button" aria-haspopup="dialog" onClick={() => openGuest(host, guest.id)}>
        <span className="guest-title">
          <strong>{guest.name}</strong>
          <small>
            {guest.kind.toUpperCase()} {guest.id}
          </small>
        </span>
        {guest.running ? (
          <>
            <Meter label="CPU" value={percent(guest.cpu)} ratio={guest.cpu} />
            <Meter label="Memory" value={bytes(guest.memoryUsed)} ratio={guest.memoryUsed / guest.memoryTotal} />
          </>
        ) : (
          <span className="guest-stopped">{pending ? PENDING_LABEL[pending] : 'Stopped'}</span>
        )}
      </button>
      <AppLinks apps={apps} compact />
    </li>
  )
}

export function Guests() {
  const { id: host, guests } = useHost()
  const history = useTelemetry((state) => state.history)
  const [query, setQuery] = useState('')
  const [filter, setFilter] = useState<Filter>('all')
  const [order, setOrder] = useState<Order>('id')

  // Sorting by the average over the visible history keeps cards from jumping around every second.
  const load = useMemo(() => {
    const totals = new Map<string, number>()
    if (order !== 'cpu') return totals
    for (const sample of history) {
      for (const { key, cpu } of findHost(sample, host)?.guests ?? []) totals.set(key, (totals.get(key) ?? 0) + cpu)
    }
    return totals
  }, [history, host, order])

  const text = query.trim().toLowerCase()
  const visible = guests
    .filter(FILTERS.find(({ id }) => id === filter)!.matches)
    .filter(({ name, proxmoxName, id, address, tags, apps }) =>
      [name, proxmoxName, String(id), address ?? '', ...tags, ...apps.map((app) => app.name)].some((value) => value.toLowerCase().includes(text)))
    .sort(COMPARE[order](load))

  return (
    <section aria-labelledby="guests-title">
      <div className="section-title">
        <h3 id="guests-title">VMs and containers</h3>
        <p>
          {count(guests.filter((guest) => guest.running).length)} of {count(guests.length)} running
        </p>
      </div>
      <div className="toolbar">
        <SearchField label="Search VMs and containers" placeholder="Name, app, ID or address" value={query} onChange={setQuery} />
        <div className="segments" role="radiogroup" aria-label="Show">
          {FILTERS.map(({ id, name, matches }) => (
            <label key={id}>
              <input type="radio" name="guest-filter" checked={filter === id} onChange={() => setFilter(id)} />
              <span>
                {name} <small>{guests.filter(matches).length}</small>
              </span>
            </label>
          ))}
        </div>
        <Select label="Sort by" options={ORDERS} value={order} onChange={setOrder} />
      </div>
      {visible.length > 0 ? (
        <ul className="guest-grid">
          {visible.map((guest) => (
            <GuestCard key={guest.key} host={host} guest={guest} />
          ))}
        </ul>
      ) : (
        <p className="empty">
          Nothing matches this search.{' '}
          <button
            type="button"
            onClick={() => {
              setQuery('')
              setFilter('all')
            }}
          >
            Show all
          </button>
        </p>
      )}
    </section>
  )
}
