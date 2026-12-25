import { useNas, useNasId, useNasSystem } from '../../state/nas'
import { moment } from '../format'
import { PageTabs } from '../PageTabs'
import type { PageSection } from '../PageTabs'
import { NasLogs } from './nas/NasLogs'
import { NasOverview } from './nas/NasOverview'
import { NasStorage } from './nas/NasStorage'
import { NasSystem } from './nas/NasSystem'

const SECTIONS: PageSection[] = [
  { id: '', name: 'Overview', body: NasOverview },
  { id: 'disks', name: 'Storage', body: NasStorage },
  { id: 'system', name: 'System', body: NasSystem },
]
/** MagiRack only keeps the log of the NAS. */
const NAS_SECTIONS: PageSection[] = [...SECTIONS, { id: 'logs', name: 'Logs', body: NasLogs }]

export function NasPage() {
  const system = useNasSystem()
  const id = useNasId()
  const { problem, name } = useNas()
  const known = name !== ''
  return (
    <>
      {problem && (
        <p className="page-problem status" data-status="failed" role="status">
          {problem.title}. {known ? `These values are from ${moment(problem.since)}.` : ''}
        </p>
      )}
      {known && <PageTabs device={id} label={system} sections={id === 'nas' ? NAS_SECTIONS : SECTIONS} />}
      {!known && problem && id === 'nas' && (
        <div className="page-body">
          <NasLogs />
        </div>
      )}
      {!known && !problem && <p className="page-body empty">Connecting to {id !== 'nas' ? 'the Docker server' : system === 'NAS' ? 'the NAS' : system}</p>}
    </>
  )
}
