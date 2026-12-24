import { source } from '../../data/source'
import type { Guest, HistoryPoint } from '../../data/types'
import { useRequest } from '../../state/useRequest'
import { Facts } from '../Facts'
import { ago, bytes, count, duration, megabits, percent } from '../format'
import { Meter } from '../Meter'
import { RangePicker } from '../RangePicker'
import { TrendChart } from '../TrendChart'
import { useTrend } from '../useTrend'

export function GuestOverview({ guest }: { guest: Guest }) {
  const { error, ...trend } = useTrend(guest.key)
  const { data: details } = useRequest(`details ${guest.key}`, () => source.guestDetails(guest.key))
  const read = (key: Exclude<keyof HistoryPoint, 'time'>) => (point: HistoryPoint) => point[key]
  const newest = details?.snapshots.reduce<number | null>((latest, { createdAt }) => Math.max(latest ?? 0, createdAt ?? 0) || null, null)

  return (
    <div className="guest-overview">
      <div className="toolbar">
        <RangePicker />
        {error && <p className="problem">{error}</p>}
      </div>
      <div className="guest-charts">
        <div className="card">
          <TrendChart {...trend} label="Processor" read={read('cpu')} format={percent} max={1} now={guest.cpu} />
        </div>
        <div className="card">
          <TrendChart {...trend} label="Memory" read={read('memoryUsed')} format={bytes} max={guest.memoryTotal} now={guest.memoryUsed} />
        </div>
        <div className="card">
          <TrendChart {...trend} label="Received" read={read('received')} format={megabits} now={guest.received ?? undefined} />
        </div>
        <div className="card">
          <TrendChart {...trend} label="Sent" read={read('sent')} format={megabits} now={guest.sent ?? undefined} />
        </div>
      </div>
      {guest.diskUsed !== null && (
        <Meter
          label="Disk"
          value={`${bytes(guest.diskUsed)} of ${bytes(guest.diskTotal)}`}
          ratio={guest.diskUsed / (guest.diskTotal || 1)}
        />
      )}
      <Facts
        items={[
          ['Address', guest.address],
          ['Uptime', guest.running ? duration(guest.uptime) : 'Stopped'],
          ['CPU cores', count(guest.cores)],
          ['Memory', bytes(guest.memoryTotal)],
          ['Disk size', guest.diskUsed === null ? bytes(guest.diskTotal) : null],
          ['Starts with the host', details && (details.startsWithHost ? 'Yes' : 'No')],
          ['Snapshots', details && `${count(details.snapshots.length)}${newest ? `, newest ${ago(newest)}` : ''}`],
          ['Tags', guest.tags.join(', ')],
        ]}
      />
    </div>
  )
}
