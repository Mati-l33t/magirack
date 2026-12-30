import { source } from '../../../data/source'
import type { BackupGroup, BackupJob, BackupStore, Telemetry } from '../../../data/types'
import { useNasId } from '../../../state/nas'
import { numberOf } from '../../../state/route'
import { useTelemetry } from '../../../state/telemetry'
import { useRequest } from '../../../state/useRequest'
import { ago, bytes, count, duration, moment, percent } from '../../format'
import { Meter } from '../../Meter'

const REFRESH_SECONDS = 120
const KINDS: Record<BackupGroup['kind'], string> = { vm: 'VM', lxc: 'LXC', host: 'Host' }

/** Name of a guest on a connected Proxmox server, as long as only one has this number. */
function guestName({ hosts }: Telemetry, { kind, id }: BackupGroup) {
  const found = kind === 'host' ? [] : hosts.flatMap(({ guests }) => guests.filter((guest) => guest.kind === kind && String(guest.id) === id))
  return found.length === 1 ? found[0].name : ''
}

function Checked({ count: total, verified, broken }: BackupGroup) {
  if (broken > 0) return <span className="status" data-status="failed">{count(broken)} damaged</span>
  if (verified === 0) return <span className="status" data-status="unknown">Not checked</span>
  return <span className="status" data-status="ok">{verified === total ? 'All good' : `${count(verified)} of ${count(total)} good`}</span>
}

function Time({ at }: { at: number }) {
  return (
    <time dateTime={new Date(at * 1000).toISOString()} data-tip={moment(at)}>
      {ago(at)}
    </time>
  )
}

/** Damaged backups come first, then the machines whose last backup is the oldest. */
const byUrgency = (a: BackupGroup, b: BackupGroup) => Number(b.broken > 0) - Number(a.broken > 0) || a.newest - b.newest

function Groups({ groups }: { groups: BackupGroup[] }) {
  const current = useTelemetry((state) => state.current)
  return (
    <table className="backups plain">
      <thead>
        <tr>
          <th scope="col">Name</th>
          <th scope="col">Latest</th>
          <th scope="col">Checked</th>
          <th scope="col">Backups</th>
          <th scope="col">Size</th>
        </tr>
      </thead>
      <tbody>
        {[...groups].sort(byUrgency).map((group) => {
          const { kind, id, namespace, note, newest, size } = group
          const name = note || guestName(current, group)
          return (
            <tr key={`${namespace} ${kind} ${id}`}>
              <th scope="row">
                {name || id}
                <small>{[name ? `${KINDS[kind]} ${id}` : KINDS[kind], namespace].filter(Boolean).join(', ')}</small>
              </th>
              <td>
                <Time at={newest} />
              </td>
              <td>
                <Checked {...group} />
              </td>
              <td>{count(group.count)}</td>
              <td>{bytes(size)}</td>
            </tr>
          )
        })}
      </tbody>
    </table>
  )
}

function Store({ store, groups }: { store: BackupStore; groups: BackupGroup[] }) {
  const { name, note, used, size, saved, fullAt, problem } = store
  const facts = [
    saved !== null && saved > 1 && `Deduplication saves space: without it, the backups would need ${saved.toFixed(1)} times as much.`,
    fullAt !== null && `At this pace, it is full around ${new Date(fullAt * 1000).toLocaleDateString('en-GB', { month: 'long', year: 'numeric' })}.`,
  ].filter(Boolean)
  return (
    <section>
      <div className="section-title">
        <h3>{name}</h3>
        {note && <p>{note}</p>}
      </div>
      {problem ? (
        <p className="status" data-status="failed">
          Not available: {problem}
        </p>
      ) : (
        <>
          {size > 0 && (
            <div className="card stack backup-store">
              <Meter label={`${bytes(used)} of ${bytes(size)}`} value={percent(used / size)} ratio={used / size} />
              {facts.length > 0 && <p>{facts.join(' ')}</p>}
            </div>
          )}
          {groups.length > 0 ? <Groups groups={groups} /> : <p className="empty">{size > 0 ? 'No backups yet' : 'Not mounted'}</p>}
        </>
      )}
    </section>
  )
}

const RESULTS: Record<BackupJob['status'], [name: string, status: string]> = {
  running: ['Running', 'warning'],
  ok: ['Finished', 'ok'],
  warning: ['With warnings', 'warning'],
  failed: ['Failed', 'failed'],
}

function Jobs({ jobs }: { jobs: BackupJob[] }) {
  return (
    <section>
      <div className="section-title">
        <h3>What it did lately</h3>
      </div>
      <table className="backups plain">
        <thead>
          <tr>
            <th scope="col">Job</th>
            <th scope="col">Started</th>
            <th scope="col">Result</th>
            <th scope="col">Took</th>
          </tr>
        </thead>
        <tbody>
          {jobs.map(({ id, label, subject, startedAt, duration: seconds, status, message }) => (
            <tr key={id}>
              <th scope="row">
                {label}
                <small>{subject}</small>
              </th>
              <td>
                <Time at={startedAt} />
              </td>
              <td>
                <span className="status" data-status={RESULTS[status][1]}>
                  {RESULTS[status][0]}
                </span>
                {message && <small>{message}</small>}
              </td>
              <td>{seconds === null ? '–' : duration(Math.max(1, seconds))}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  )
}

/** Everything on a server that keeps backups. */
export function NasBackups() {
  const server = numberOf(useNasId())
  const { data, error } = useRequest(`nas backups ${server}`, () => source.nasBackups(server), REFRESH_SECONDS)
  if (!data) return <p className="empty">{error ?? 'Reading the list of backups'}</p>
  return (
    <>
      {data.stores.map((store) => (
        <Store key={store.name} store={store} groups={data.groups.filter((group) => group.store === store.name)} />
      ))}
      {data.stores.length === 0 && <p className="empty">This server has no datastore yet</p>}
      {data.jobs.length > 0 && <Jobs jobs={data.jobs} />}
    </>
  )
}
