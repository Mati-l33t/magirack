import { useTelemetry } from '../../state/telemetry'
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
  { id: 'logs', name: 'Logs', body: NasLogs },
]

export function NasPage() {
  const problem = useTelemetry((state) => state.current.nas?.problem)
  const known = useTelemetry((state) => Boolean(state.current.nas?.name))
  return (
    <>
      {problem && (
        <p className="page-problem status" data-status="failed" role="status">
          {problem.title}. {known ? `These values are from ${moment(problem.since)}.` : ''}
        </p>
      )}
      {known && <PageTabs device="nas" label="OpenMediaVault" sections={SECTIONS} />}
      {!known && problem && (
        <div className="page-body">
          <NasLogs />
        </div>
      )}
      {!known && !problem && <p className="page-body empty">Connecting to OpenMediaVault</p>}
    </>
  )
}
