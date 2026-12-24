import { source } from '../../data/source'
import type { Guest } from '../../data/types'
import { useRequest } from '../../state/useRequest'
import { TaskList } from '../TaskList'

const REFRESH_SECONDS = 5

export function GuestLogs({ guest }: { guest: Guest }) {
  const { data: tasks, error } = useRequest(`tasks ${guest.key}`, () => source.guestTasks(guest.key), REFRESH_SECONDS)
  if (!tasks) return <p className="empty">{error ?? 'Loading tasks'}</p>
  if (tasks.length === 0) return <p className="empty">Proxmox has no tasks for {guest.name}.</p>
  return <TaskList tasks={tasks} guestId={guest.id} />
}
