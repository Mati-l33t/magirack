import type { Disk, Pool, Storage } from '../../../data/types'
import { useHost } from '../../../state/hosts'
import { bytes, percent } from '../../format'
import { Meter } from '../../Meter'

const TYPES: Record<string, string> = {
  btrfs: 'Btrfs',
  cephfs: 'CephFS',
  cifs: 'SMB share',
  dir: 'Folder',
  iscsi: 'iSCSI',
  lvm: 'LVM',
  lvmthin: 'LVM-thin',
  nfs: 'NFS share',
  pbs: 'Proxmox Backup Server',
  rbd: 'Ceph',
  zfspool: 'ZFS',
}

const CONTENT: Record<string, string> = {
  images: 'VM disks',
  rootdir: 'LXC disks',
  backup: 'backups',
  iso: 'ISO images',
  vztmpl: 'LXC templates',
  snippets: 'snippets',
  import: 'imports',
}

const KINDS: Record<string, string> = { ssd: 'SSD', hdd: 'Hard disk', nvme: 'NVMe SSD' }

const HEALTH: Record<Disk['health'], string> = {
  ok: 'Healthy',
  warning: 'Running hot',
  failed: 'Failed',
  unknown: 'Not reported',
}

const sentence = (text: string) => text.charAt(0).toUpperCase() + text.slice(1)

function Used({ used, capacity }: { used: number; capacity: number }) {
  const ratio = used / (capacity || 1)
  return <Meter label={`${bytes(used)} of ${bytes(capacity)}`} value={percent(ratio)} ratio={ratio} />
}

function StorageCard({ storage: { name, type, online, used, capacity, content } }: { storage: Storage }) {
  return (
    <li className="card" data-attention={!online}>
      <header>
        <strong>{name}</strong>
        <span>{TYPES[type] ?? type}</span>
      </header>
      {online ? (
        <Used used={used} capacity={capacity} />
      ) : (
        <p className="status" data-status="failed">
          Offline
        </p>
      )}
      {content.length > 0 && <p>{sentence(content.map((entry) => CONTENT[entry] ?? entry).join(', '))}</p>}
    </li>
  )
}

function PoolCard({ pool: { name, used, capacity, state, health } }: { pool: Pool }) {
  return (
    <li className="card" data-attention={health !== 'ok'}>
      <header>
        <strong>{name}</strong>
        <span className="status" data-status={health}>
          {sentence(state)}
        </span>
      </header>
      <Used used={used} capacity={capacity} />
    </li>
  )
}

function Disks({ disks }: { disks: Disk[] }) {
  const showsLife = disks.some(({ lifeLeft }) => lifeLeft !== null)
  return (
    <table className="wide-first">
      <thead>
        <tr>
          <th scope="col">Disk</th>
          <th scope="col" className="optional">
            Type
          </th>
          <th scope="col">Size</th>
          <th scope="col" className="optional">
            Used for
          </th>
          {showsLife && <th scope="col">Life left</th>}
          <th scope="col">Health</th>
        </tr>
      </thead>
      <tbody>
        {disks.map(({ id, model, serial, kind, use, capacity, lifeLeft, health }) => (
          <tr key={id}>
            <th scope="row">
              {id}
              <small>{[model, serial].filter(Boolean).join(', ')}</small>
            </th>
            <td className="optional">{(kind && KINDS[kind]) || '–'}</td>
            <td>{bytes(capacity)}</td>
            <td className="optional">{use ? sentence(use) : '–'}</td>
            {showsLife && <td>{lifeLeft === null ? '–' : percent(lifeLeft)}</td>}
            <td>
              <span className="status" data-status={health}>
                {HEALTH[health]}
              </span>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

export function HostStorage() {
  const { storages, pools, disks } = useHost()
  return (
    <>
      <section>
        <div className="section-title">
          <h3>Storage</h3>
        </div>
        <ul className="bays">
          {storages.map((storage) => (
            <StorageCard key={storage.name} storage={storage} />
          ))}
        </ul>
      </section>
      {pools.length > 0 && (
        <section>
          <div className="section-title">
            <h3>ZFS pools</h3>
          </div>
          <ul className="bays">
            {pools.map((pool) => (
              <PoolCard key={pool.name} pool={pool} />
            ))}
          </ul>
        </section>
      )}
      {disks.length > 0 && (
        <section>
          <div className="section-title">
            <h3>Disks</h3>
          </div>
          <Disks disks={disks} />
          {disks.every(({ health }) => health === 'unknown') && (
            <p className="note">Proxmox cannot see the health of these disks. That is normal behind a RAID controller.</p>
          )}
        </section>
      )}
    </>
  )
}
