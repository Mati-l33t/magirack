import type { HostStatus } from '../data/types'

export interface BackupStorage {
  name: string
  /** It is on a Proxmox Backup Server. */
  backupServer: boolean
  /** It can also hold the disks of guests. */
  disks: boolean
}

/** Names end up in commands for the shell, so everything unusual is left out. */
const USUAL_NAME = /^[a-z][\w.-]*$/i

const rank = ({ backupServer, disks }: BackupStorage) => (backupServer ? 0 : disks ? 2 : 1)

/** Where the servers of a connection can save backups, the safest first. */
export function backupStorages(hosts: HostStatus[], connection: number): BackupStorage[] {
  const found = new Map<string, BackupStorage>()
  for (const { id, storages } of hosts) {
    if (Number(id.split('.')[0]) !== connection) continue
    for (const { name, type, content } of storages) {
      if (!content.includes('backup') || !USUAL_NAME.test(name)) continue
      found.set(name, { name, backupServer: type === 'pbs', disks: content.includes('images') || content.includes('rootdir') })
    }
  }
  return [...found.values()].sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name))
}
