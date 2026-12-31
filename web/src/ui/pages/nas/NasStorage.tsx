import type { DiskArray, NasDisk } from '../../../data/types'
import { TRUENAS, useNas, useNasSystem } from '../../../state/nas'
import { BACKUP_SERVER } from '../../../state/servers'
import { bytes, count, degrees, percent } from '../../format'
import { Meter } from '../../Meter'

const HOURS_PER_YEAR = 8766
const KINDS: Record<string, string> = { ssd: 'SSD', hdd: 'Hard disk', nvme: 'NVMe SSD' }
const FILE_SYSTEMS: Record<string, string> = { datastore: 'Datastore', 'datastore on the same disk': 'Datastore on the same disk', btrfs: 'Btrfs', mergerfs: 'Pool (mergerfs)', ntfs3: 'NTFS', xfs: 'XFS', zfs: 'ZFS' }

/** Where the health of the disks comes from, when MagiRack has no program on the server. */
const DISK_NOTES: Record<string, string> = {
  [TRUENAS]: 'TrueNAS watches the disks itself. A disk is healthy when its pool has no trouble with it and there is no warning about it.',
  [BACKUP_SERVER]: 'Proxmox Backup Server reads the health from the disks. It tells nothing about their temperature and age.',
}

const sentence = (text: string) => text.charAt(0).toUpperCase() + text.slice(1)

function ArrayCard({ array: { name, level, capacity, state, health, progress, disks, missing } }: { array: DiskArray }) {
  return (
    <li className="card" data-attention={health !== 'ok'}>
      <header>
        <strong>
          {name} <span>{level}</span>
        </strong>
        <span className="status" data-status={health}>
          {sentence(state)}
        </span>
      </header>
      {progress !== null && <Meter label={sentence(state)} value={percent(progress)} ratio={progress} limits={[2, 2]} />}
      <p>
        {bytes(capacity)}
        {disks.length > 0 && `, ${disks.length === 1 ? '1 disk' : `${count(disks.length)} disks`}: ${disks.join(', ')}`}
        {missing > 0 && `, ${count(missing)} missing`}
      </p>
    </li>
  )
}

function DiskTable({ disks }: { disks: NasDisk[] }) {
  return (
    <table className="wide-first">
      <thead>
        <tr>
          <th scope="col">Disk</th>
          <th scope="col">Size</th>
          <th scope="col" className="optional">
            Used for
          </th>
          <th scope="col" className="optional">
            Age
          </th>
          <th scope="col">Temperature</th>
          <th scope="col">Health</th>
        </tr>
      </thead>
      <tbody>
        {disks.map(({ id, model, serial, kind, use, capacity, hours, lifeLeft, temperature, health, note }) => (
          <tr key={id}>
            <th scope="row">
              {id}
              <small>{[kind && KINDS[kind], model, serial].filter(Boolean).join(', ')}</small>
            </th>
            <td>{bytes(capacity)}</td>
            <td className="optional">{use || '–'}</td>
            <td className="optional">{hours === null ? '–' : `${(hours / HOURS_PER_YEAR).toFixed(1)} years`}</td>
            <td>{temperature === null ? '–' : degrees(temperature)}</td>
            <td>
              <span className="status" data-status={health}>
                {note || (health === 'ok' ? 'Healthy' : 'Not reported')}
              </span>
              {lifeLeft !== null && <small>{percent(lifeLeft)} of its life left</small>}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

export function NasStorage() {
  const system = useNasSystem()
  const { fileSystems, arrays, disks } = useNas()
  return (
    <>
      {fileSystems.length > 0 && (
        <section>
          <div className="section-title">
            <h3>File systems</h3>
          </div>
          <ul className="bays">
            {fileSystems.map(({ name, type, used, capacity }) => (
              <li key={name} className="card">
                <header>
                  <strong>{name}</strong>
                  <span>{FILE_SYSTEMS[type] ?? type}</span>
                </header>
                <Meter label={`${bytes(used)} of ${bytes(capacity)}`} value={percent(used / (capacity || 1))} ratio={used / (capacity || 1)} />
              </li>
            ))}
          </ul>
        </section>
      )}
      {arrays.length > 0 && (
        <section>
          <div className="section-title">
            <h3>RAID</h3>
          </div>
          <ul className="bays">
            {arrays.map((array) => (
              <ArrayCard key={array.name} array={array} />
            ))}
          </ul>
        </section>
      )}
      {disks.length > 0 && (
        <section>
          <div className="section-title">
            <h3>Disks</h3>
          </div>
          <DiskTable disks={disks} />
          <p className="note">{DISK_NOTES[system] ?? 'Health and temperature are read every 30 minutes, and never from a sleeping disk.'}</p>
        </section>
      )}
    </>
  )
}
