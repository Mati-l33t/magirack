import { source } from '../../../data/source'
import type { Backups as BackupData, RunningBackup } from '../../../data/types'
import { useHost, useHostId } from '../../../state/hosts'
import { guestPage, openPage, openSettings } from '../../../state/route'
import { useIsOwner } from '../../../state/session'
import { useRequest } from '../../../state/useRequest'
import { ago, duration, moment, percent } from '../../format'

const REFRESH_SECONDS = 60

type Entry = BackupData['guests'][number]

/** Failed backups come first, then guests that no job covers, then the oldest backups. */
const urgency = ({ last, scheduled }: Entry) => (last && !last.ok ? 0 : !scheduled ? 1 : 2)
const byUrgency = (a: Entry, b: Entry) =>
  urgency(a) - urgency(b) || (a.lastSuccess?.startedAt ?? 0) - (b.lastSuccess?.startedAt ?? 0) || a.name.localeCompare(b.name)

function Result({ last, scheduled, backup }: Entry & { backup: RunningBackup | undefined }) {
  if (backup) return <span className="status" data-status="ok">Running{backup.progress !== null && ` ${percent(backup.progress)}`}</span>
  if (last && !last.ok) return <span className="status" data-status="failed" data-tip={last.error || undefined}>Failed</span>
  if (!scheduled) return <span className="status" data-status="warning">No backup job</span>
  if (!last) return <span className="status" data-status="unknown">Not run yet</span>
  return <span className="status" data-status="ok">Finished</span>
}

export function Backups() {
  const host = useHostId()
  const { control, guests } = useHost()
  const running = new Map(guests.map(({ key, backup }) => [key, backup]))
  const owner = useIsOwner()
  const { data, error } = useRequest(`backups ${host}`, () => source.backups(host), REFRESH_SECONDS)
  if (!data) return <p className="empty">{error ?? 'Reading the backup history'}</p>
  return (
    <>
      {data.jobs.length > 0 && (
        <section>
          <div className="section-title">
            <h3>Schedule</h3>
          </div>
          <ul className="bays jobs">
            {data.jobs.map(({ id, comment, schedule, storage, enabled, nextRun }) => (
              <li key={id} className="card">
                <header>
                  <strong>{comment || schedule}</strong>
                  <span>{enabled ? `to ${storage}` : 'Off'}</span>
                </header>
                <p>{enabled && nextRun ? `Next run ${moment(nextRun)}` : 'Does not run by itself'}</p>
              </li>
            ))}
          </ul>
        </section>
      )}
      <section>
        <div className="section-title">
          <h3>VMs and containers</h3>
          <p>From the task history of the last 35 days</p>
        </div>
        <table className="backups">
          <thead>
            <tr>
              <th scope="col">Name</th>
              <th scope="col">Last run</th>
              <th scope="col">Last good backup</th>
              <th scope="col">Size</th>
              <th scope="col">Took</th>
            </tr>
          </thead>
          <tbody>
            {[...data.guests].sort(byUrgency).map((guest) => (
              <tr key={guest.key} onClick={() => openPage(guestPage(host, guest.id))}>
                <th scope="row">
                  <button type="button" onClick={(event) => {
                    event.stopPropagation()
                    openPage(guestPage(host, guest.id))
                  }}>
                    {guest.name}
                  </button>
                </th>
                <td>
                  <Result {...guest} backup={running.get(guest.key)} />
                </td>
                <td>
                  {guest.lastSuccess ? (
                    <time dateTime={new Date(guest.lastSuccess.startedAt * 1000).toISOString()} data-tip={moment(guest.lastSuccess.startedAt)}>
                      {ago(guest.lastSuccess.startedAt)}
                    </time>
                  ) : (
                    'None'
                  )}
                </td>
                <td>{guest.lastSuccess?.size || '–'}</td>
                <td>{guest.lastSuccess?.duration != null ? duration(guest.lastSuccess.duration) : '–'}</td>
              </tr>
            ))}
          </tbody>
        </table>
        <p className="note">
          Proxmox reported these results. MagiRack does not check that the backup files are still there.
          {owner && control.backups && ' To make a backup now, open one of them.'}
        </p>
        {owner && !control.backups && (
          <button type="button" className="quiet" onClick={() => openSettings('proxmox')}>
            Turn on "Back up now"
          </button>
        )}
      </section>
    </>
  )
}
