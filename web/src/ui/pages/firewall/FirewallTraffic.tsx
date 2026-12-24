import { useState } from 'react'
import { source } from '../../../data/source'
import type { PacketAction, Packets, PacketTotals } from '../../../data/types'
import { useTelemetry } from '../../../state/telemetry'
import { useNow } from '../../../state/useNow'
import { useRequest } from '../../../state/useRequest'
import { useSettled } from '../../../state/useSettled'
import { Scale } from '../../Figures'
import { count, date, weekday } from '../../format'
import { SearchField } from '../../SearchField'
import { Segments } from '../../Segments'
import type { Choice } from '../../Segments'
import { serviceName } from '../../services'
import { Reported } from './Reported'
import { useFirewall } from './useFirewall'

const REFRESH_SECONDS = 4
const TOTALS_REFRESH_SECONDS = 30
/** Entries of the first request, and of every step further back. */
const PART = 100
const MOST = 2000
const SHOWN = 5
/** The log of a whole day may miss this many seconds. */
const NEARLY = 1800
/** A firewall that blocks this much every minute, but notes nothing for this many seconds, writes no log. */
const BUSY = 5
const LONGEST_BREAK = 3600

const ACTIONS: Choice<PacketAction>[] = [
  { id: 'blocked', name: 'Blocked' },
  { id: 'allowed', name: 'Allowed' },
  { id: 'all', name: 'All' },
]

const seconds = ({ time }: Packets) => time / 1e6
const exactClock = (time: number) => new Date(time / 1000).toLocaleTimeString('en-GB')
const portName = (protocol: string, port: number) => serviceName(port) ?? `Port ${port}/${protocol}`

interface RankedProps {
  title: string
  note: string
  rows: { key: string; name: string; detail: string; count: number; search: string }[]
  onSearch: (search: string) => void
}

/** The most frequent ones with bars. A click looks them up in the log. */
function Ranked({ title, note, rows, onSearch }: RankedProps) {
  const most = rows[0]?.count ?? 1
  return (
    <section className="card ranked">
      <h3>{title}</h3>
      <p>{note}</p>
      <ol>
        {rows.slice(0, SHOWN).map(({ key, name, detail, count: times, search }) => (
          <li key={key}>
            <button type="button" data-tip="Show in the log" onClick={() => onSearch(search)}>
              <strong>{name}</strong>
              <small>{detail}</small>
              <span>{count(times)}</span>
              <Scale ratio={times / most} />
            </button>
          </li>
        ))}
      </ol>
    </section>
  )
}

function Totals({ totals, onSearch }: { totals: PacketTotals; onSearch: (search: string) => void }) {
  const { since, blocked, sourceCount, sources, targets } = totals
  const now = useNow()
  if (blocked === 0) return null
  const whole = now - since / 1e6 > 86_400 - NEARLY
  const period = whole ? 'in the last 24 hours' : `since ${weekday(since / 1e6)}`
  return (
    <div className="halves">
      <Ranked
        title="Who was blocked"
        note={`${count(sourceCount)} ${sourceCount === 1 ? 'address' : 'addresses'} ${period}`}
        rows={sources.map(({ address, name, count: times }) => ({ key: address, name: name || address, detail: name && address, count: times, search: address }))}
        onSearch={onSearch}
      />
      <Ranked
        title="What they were after"
        note={`${count(blocked)} blocked ${period}`}
        rows={targets.map(({ protocol, port, count: times }) => ({
          key: `${protocol} ${port}`,
          name: portName(protocol, port),
          detail: serviceName(port) ? `Port ${port}/${protocol}` : '',
          count: times,
          search: String(port),
        }))}
        onSearch={onSearch}
      />
    </div>
  )
}

/** An address with its name, when it is known. */
function End({ address, name }: { address: string; name: string }) {
  return name ? <strong data-tip={address}>{name}</strong> : <strong className="address">{address}</strong>
}

function Entry({ entry }: { entry: Packets }) {
  const { time, count: times, blocked, incoming, network, device, protocol, source: from, sourceName, target, targetName, targetPort, ruleName } = entry
  return (
    <li data-blocked={blocked}>
      <time>{exactClock(time)}</time>
      <span className="packet-ends">
        <End address={from} name={sourceName} />
        <i role="img" aria-label="to" />
        <End address={target} name={targetName} />
        {times > 1 && <small className="times">{count(times)} times</small>}
      </span>
      <span className="packet-port">
        {targetPort > 0 ? portName(protocol, targetPort) : protocol.toUpperCase()}
        {targetPort > 0 && serviceName(targetPort) && <small>{`${targetPort}/${protocol}`}</small>}
      </span>
      <span className="packet-rule">
        {blocked ? 'Blocked' : 'Allowed'} {incoming ? 'from' : 'towards'} {network || device}
        <small>{ruleName}</small>
      </span>
    </li>
  )
}

/** Tells when pfSense itself writes no log, on purpose or not. */
function StoppedLog({ newest }: { newest: number | null }) {
  const now = useNow()
  const blocked = useFirewall().networks.reduce((sum, { blockedPerMinute }) => sum + (blockedPerMinute ?? 0), 0)
  if (blocked < BUSY || (newest !== null && now - newest < LONGEST_BREAK)) return null
  return (
    <p className="card stopped-log">
      pfSense {newest === null ? 'writes nothing to its firewall log' : `has written nothing to its firewall log since ${weekday(newest)}`}, although it
      blocks about {count(Math.round(blocked))} connections a minute. To see them here, open Status, System Logs, Settings in pfSense, tick{' '}
      <strong>Log firewall default blocks</strong> and press Save.
    </p>
  )
}

function Traffic() {
  const [action, setAction] = useState<PacketAction>('blocked')
  const [query, setQuery] = useState('')
  const search = useSettled(query)
  const end = useTelemetry(({ past, current }) => (past ? current.time : null))
  const place = `${action} ${search} ${end}`
  const [part, setPart] = useState({ place, limit: PART })
  const limit = part.place === place ? part.limit : PART
  const { data, error } = useRequest(
    `packets ${limit} ${place}`,
    () => source.packets({ before: end === null ? undefined : end * 1e6, action, search, limit }),
    end === null ? REFRESH_SECONDS : undefined,
  )
  const { data: totals } = useRequest('packet totals', source.packetTotals, TOTALS_REFRESH_SECONDS)
  // The entries from before stay until the new ones are there.
  const [shown, setShown] = useState<Packets[] | null>(null)
  if (data && data !== shown) setShown(data)
  const entries = shown ?? []

  const complete = end === null && action === 'blocked' && search === '' && query === ''
  return (
    <>
      {complete && shown && <StoppedLog newest={entries.length > 0 ? seconds(entries[0]) : null} />}
      {totals && end === null && <Totals totals={totals} onSearch={setQuery} />}
      <section>
        <div className="toolbar">
          <Segments label="Entries" options={ACTIONS} value={action} onChange={setAction} />
          <SearchField label="Search the firewall log" placeholder="Address, name, port or rule" value={query} onChange={setQuery} />
        </div>
        {entries.length > 0 ? (
          <ol className="packets">
            {entries.map((entry, index) => {
              const previous = entries[index - 1]
              return [
                previous && date(seconds(previous)) !== date(seconds(entry)) && (
                  <li key={`day ${entry.time}`} className="packet-day">
                    {date(seconds(entry))}
                  </li>
                ),
                <Entry key={entry.time} entry={entry} />,
              ]
            })}
          </ol>
        ) : (
          <p className="empty">{error ?? (!shown ? 'Loading the firewall log' : search ? 'Nothing matches this search.' : 'There are no entries from this time.')}</p>
        )}
        {entries.length >= limit && limit < MOST && (
          <button type="button" className="button packets-more" onClick={() => setPart({ place, limit: limit + 2 * PART })}>
            Show earlier entries
          </button>
        )}
      </section>
      {action !== 'blocked' && (
        <p className="note">pfSense only notes allowed connections of rules where logging is on. You can turn it on in each rule under Firewall, Rules.</p>
      )}
    </>
  )
}

export function FirewallTraffic() {
  return (
    <Reported title="See who your firewall blocks">
      <Traffic />
    </Reported>
  )
}
