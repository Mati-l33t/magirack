import type { NasStatus, Telemetry } from '../data/types'

export const BACKUP_SERVER = 'Proxmox Backup Server'

/** Parts of the settings with servers that are read by the program of MagiRack or over their API. */
export type ServerSection = 'backup-server' | 'nas' | 'docker'

export const isBackupServer = (nas: NasStatus) => nas.system === BACKUP_SERVER

/** Every server of a part of the settings. A backup server stands in the rack like a NAS, but is connected on its own. */
export const serversOf = (section: ServerSection, { nasServers, dockers }: Telemetry) =>
  section === 'docker' ? dockers : nasServers.filter((server) => isBackupServer(server) === (section === 'backup-server'))
