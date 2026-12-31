import { kindOf, useNas, useNasId, useNasSystem } from '../../state/nas'
import { BACKUP_SERVER } from '../../state/servers'
import { isNas } from '../../state/route'
import { useIsOwner } from '../../state/session'
import { moment } from '../format'
import { PageTabs } from '../PageTabs'
import type { PageSection } from '../PageTabs'
import { NasBackups } from './nas/NasBackups'
import { NasLogs } from './nas/NasLogs'
import { NasOverview } from './nas/NasOverview'
import { NasStorage } from './nas/NasStorage'
import { NasSystem } from './nas/NasSystem'

const SECTIONS: PageSection[] = [
  { id: '', name: 'Overview', body: NasOverview },
  { id: 'disks', name: 'Storage', body: NasStorage },
  { id: 'system', name: 'System', body: NasSystem },
]
/** MagiRack keeps the system log of a NAS, and not that of a Docker server. */
const NAS_SECTIONS: PageSection[] = [...SECTIONS, { id: 'logs', name: 'Logs', body: NasLogs, ownerOnly: true }]
const BACKUP_SECTIONS: PageSection[] = [SECTIONS[0], { id: 'backups', name: 'Backups', body: NasBackups }, ...SECTIONS.slice(1)]

/** The page of a NAS or a Docker server. */
export function NasPage() {
  const system = useNasSystem()
  const id = useNasId()
  const { problem, name, backups } = useNas()
  const owner = useIsOwner()
  const known = name !== ''
  const sections = backups ? BACKUP_SECTIONS : isNas(id) ? NAS_SECTIONS : SECTIONS
  return (
    <>
      {problem && (
        <p className="page-problem status" data-status="failed" role="status">
          {problem.title}. {known ? `These values are from ${moment(problem.since)}.` : ''}
        </p>
      )}
      {known && <PageTabs device={id} label={system} sections={sections} />}
      {!known && problem && isNas(id) && system !== BACKUP_SERVER && owner && (
        <div className="page-body">
          <NasLogs />
        </div>
      )}
      {!known && !problem && <p className="page-body empty">Connecting to {isNas(id) && system !== 'NAS' ? system : `the ${kindOf(id)}`}</p>}
    </>
  )
}
