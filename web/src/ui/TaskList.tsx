import { useState } from 'react'
import { source } from '../data/source'
import type { GuestTask, HostTask } from '../data/types'
import { useHostId } from '../state/hosts'
import { useRequest } from '../state/useRequest'
import { duration, moment } from './format'

const REFRESH_SECONDS = 15

const RESULT: Record<GuestTask['status'], { name: string; status: string }> = {
  running: { name: 'Running', status: 'warning' },
  ok: { name: 'Finished', status: 'ok' },
  warning: { name: 'With warnings', status: 'warning' },
  failed: { name: 'Failed', status: 'failed' },
}

type Task = GuestTask & Partial<Pick<HostTask, 'subject'>>

function TaskOutput({ task, guestId }: { task: Task; guestId?: number }) {
  const host = useHostId()
  const { data, error } = useRequest(
    `log ${task.id} ${task.status}`,
    async () => task.output ?? source.taskLog(host, task.id, guestId),
    task.status === 'running' && !task.output ? REFRESH_SECONDS : undefined,
  )
  return (
    <section aria-label={`${task.label} output`}>
      <p>
        Started by {task.user}
        {task.duration !== null && `, took ${duration(Math.max(1, task.duration))}`}
      </p>
      <pre>{(task.output ?? data)?.join('\n') ?? error ?? 'Loading'}</pre>
    </section>
  )
}

/** Tasks on one side, the output of the selected one on the other. */
export function TaskList({ tasks, guestId }: { tasks: Task[]; guestId?: number }) {
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const selected = tasks.find(({ id }) => id === selectedId) ?? tasks[0]
  return (
    <div className="logs">
      <ul aria-label="Tasks">
        {tasks.map((task) => (
          <li key={task.id}>
            <button type="button" aria-pressed={task === selected} onClick={() => setSelectedId(task.id)}>
              <strong>
                {task.label}
                {task.subject && <span>{task.subject}</span>}
              </strong>
              <time dateTime={new Date(task.startedAt * 1000).toISOString()}>{moment(task.startedAt)}</time>
              <span className="status" data-status={RESULT[task.status].status}>
                {RESULT[task.status].name}
              </span>
            </button>
          </li>
        ))}
      </ul>
      <TaskOutput task={selected} guestId={guestId} />
    </div>
  )
}
