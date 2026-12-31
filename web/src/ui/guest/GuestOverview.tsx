import { source } from '../../data/source'
import type { Backups, Guest, HistoryPoint } from '../../data/types'
import { useHostId } from '../../state/hosts'
import { useRequest } from '../../state/useRequest'
import { Facts } from '../Facts'
import { ago, bytes, count, duration, megabits, percent } from '../format'
import { Meter } from '../Meter'
import { RangePicker } from '../RangePicker'
import { TrendChart } from '../TrendChart'
import { useTrend } from '../useTrend'
import { BackupStatus } from './BackupStatus'

const REFRESH_SECONDS = 60

function lastBackup(known: Backups['guests'][number] | undefined) {
  if (!known) return null
  if (!known.lastSuccess) return 'None in the last 35 days'
  const { startedAt, size } = known.lastSuccess
  return size ? `${ago(startedAt)}, ${size}` : ago(startedAt)
}

export function GuestOverview({ guest }: { guest: Guest }) {
  const { error, ...trend } = useTrend(guest.key)
  const { data: details } = useRequest(`details ${guest.key}`, () => source.guestDetails(guest.key))
  const host = useHostId()
  // A backup that has just ended is asked for at once.
  const { data: backups } = useRequest(`backups ${host} ${guest.backup === undefined}`, () => source.backups(host), REFRESH_SECONDS)
  const backup = backups?.guests.find(({ key }) => key === guest.key)
  const read = (key: Exclude<keyof HistoryPoint, 'time'>) => (point: HistoryPoint) => point[key]
  const newest = details?.snapshots.reduce<number | null>((latest, { createdAt }) => Math.max(latest ?? 0, createdAt ?? 0) || null, null)

  return (
    <div className="guest-overview">
      <BackupStatus guest={guest} last={backup?.last} />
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
          ['Last backup', lastBackup(backup)],
          ['Tags', guest.tags.join(', ')],
        ]}
      />
    </div>
  )
}
