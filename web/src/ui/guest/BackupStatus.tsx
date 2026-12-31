import { useState } from 'react'
import type { ReactNode } from 'react'
import type { Backups, Guest, RunningBackup } from '../../data/types'
import { progressOf } from '../../state/backupProgress'
import { useTelemetry } from '../../state/telemetry'
import { Scale } from '../Figures'
import { ago, duration, percent, span } from '../format'

/** Estimates are shown in steps, so that they do not look exact. */
const STEP = 0.05

interface CardProps {
  status: 'busy' | 'ok' | 'failed'
  title: string
  detail?: string
  children?: ReactNode
}

const Card = ({ status, title, detail, children }: CardProps) => (
  <div className="card backup-status">
    <p role="status">
      <strong className="status" data-status={status}>{title}</strong>
    </p>
    {detail && <span>{detail}</span>}
    {children}
  </div>
)

function Running({ kind, backup }: { kind: Guest['kind']; backup: RunningBackup }) {
  // The time of the data also fits while an earlier moment is shown.
  const time = useTelemetry(({ current }) => current.time)
  if (backup.waiting) return <Card status="busy" title="Waiting for another backup to end" />
  const { ratio, estimated, elapsed, left } = progressOf(kind, backup, time)
  const share = ratio !== null && (estimated ? `about ${percent(Math.round(ratio / STEP) * STEP)}` : percent(ratio))
  const { usual } = backup
  const rest =
    left !== null ? `${left < 60 ? 'less than a minute' : `about ${span(left)}`} left` : usual !== null && `the last one took ${duration(usual)}`
  return (
    <Card status="busy" title="Backing up" detail={[share, `${duration(elapsed)} so far`, rest].filter(Boolean).join(' · ')}>
      {/* Without a share there is no bar. One that keeps moving is too much for a tablet with a slow graphics chip. */}
      {ratio !== null && (
        <div className="meter-track" role="progressbar" aria-label="Backup" aria-valuenow={Math.round(ratio * 100)}>
          <Scale ratio={ratio} />
        </div>
      )}
    </Card>
  )
}

/** Shows how far a running backup is. One that ended while the window was open stays there with its result, and a failed one until the next. */
export function BackupStatus({ guest, last }: { guest: Guest; last: Backups['guests'][number]['last'] | undefined }) {
  const { backup, kind } = guest
  const [seen, setSeen] = useState(backup?.taskId)
  if (backup && backup.taskId !== seen) setSeen(backup.taskId)
  if (backup) return <Running kind={kind} backup={backup} />
  if (!last) return null
  if (!last.ok) {
    return (
      <Card status="failed" title="The last backup failed" detail={ago(last.startedAt)}>
        {last.error && <p className="problem">{last.error}</p>}
      </Card>
    )
  }
  if (last.taskId !== seen) return null
  const took = last.duration !== null && `took ${duration(last.duration)}`
  return <Card status="ok" title="Backup complete" detail={[last.size, took].filter(Boolean).join(' · ')} />
}
