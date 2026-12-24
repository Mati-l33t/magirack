import { useLayoutEffect, useRef, useState } from 'react'
import { source } from '../../../data/source'
import { useHostId } from '../../../state/hosts'
import { useRequest } from '../../../state/useRequest'
import { SearchField } from '../../SearchField'
import { Segments } from '../../Segments'
import type { Choice } from '../../Segments'
import { Command } from '../../settings/Command'
import { TaskList } from '../../TaskList'

const REFRESH_SECONDS = 15
/** Close enough to the end to keep following new lines. */
const FOLLOW_DISTANCE = 40

type View = 'all' | 'failed' | 'system'

const VIEWS: Choice<View>[] = [
  { id: 'all', name: 'All tasks' },
  { id: 'failed', name: 'Failed tasks' },
  { id: 'system', name: 'System log' },
]

const contains = (text: string, query: string) => text.toLowerCase().includes(query.trim().toLowerCase())

function Tasks({ onlyFailed, query }: { onlyFailed: boolean; query: string }) {
  const host = useHostId()
  const { data, error } = useRequest(`host tasks ${host} ${onlyFailed}`, () => source.hostTasks(host, onlyFailed), REFRESH_SECONDS)
  if (!data) return <p className="empty">{error ?? 'Loading tasks'}</p>
  const tasks = data.filter(({ label, subject, user }) => contains(`${label} ${subject} ${user}`, query))
  if (tasks.length > 0) return <TaskList tasks={tasks} />
  return <p className="empty">{query ? 'Nothing matches this search.' : onlyFailed ? 'No task has failed.' : 'Proxmox has no tasks yet.'}</p>
}

/** Makes a value safe to paste in a shell. */
const quote = (value: string) => `'${value.replaceAll("'", `'\\''`)}'`

const permission = (tokenId: string) =>
  [
    'pveum role add MagiRackLogs --privs Sys.Syslog 2>/dev/null',
    `pveum acl modify / --users ${quote(tokenId.split('!')[0])} --roles MagiRackLogs`,
    `pveum acl modify / --tokens ${quote(tokenId)} --roles MagiRackLogs`,
  ].join('\n')

function PermissionNeeded() {
  const host = useHostId()
  const { data } = useRequest('proxmox', source.connections)
  const connection = data?.find(({ hosts }) => hosts.some(({ id }) => id === host))
  if (!connection) return null
  return (
    <section className="permission">
      <h3>MagiRack may not read the system log yet</h3>
      <p>
        Paste these commands into the shell of your Proxmox server. They only add the right to read logs. The log shows up here by itself.
      </p>
      <Command>{permission(connection.tokenId)}</Command>
    </section>
  )
}

function SystemLog({ query }: { query: string }) {
  const host = useHostId()
  const { data, error } = useRequest(`journal ${host}`, () => source.journal(host), REFRESH_SECONDS)
  const box = useRef<HTMLPreElement>(null)
  const follows = useRef(true)
  const lines = data?.lines.filter((line) => contains(line, query))
  const text = lines?.join('\n')

  useLayoutEffect(() => {
    if (box.current && follows.current) box.current.scrollTop = box.current.scrollHeight
  }, [text])

  if (!data) return <p className="empty">{error ?? 'Loading the system log'}</p>
  if (!data.allowed) return <PermissionNeeded />
  if (!text) return <p className="empty">{query ? 'Nothing matches this search.' : 'The system log is empty.'}</p>
  return (
    <pre
      ref={box}
      className="journal"
      tabIndex={0}
      aria-label="System log"
      onScroll={({ currentTarget: { scrollHeight, scrollTop, clientHeight } }) => {
        follows.current = scrollHeight - scrollTop - clientHeight < FOLLOW_DISTANCE
      }}
    >
      {text}
    </pre>
  )
}

export function Logs() {
  const [view, setView] = useState<View>('all')
  const [query, setQuery] = useState('')
  return (
    <div className="log-page">
      <div className="toolbar">
        <Segments label="Log" options={VIEWS} value={view} onChange={setView} />
        <SearchField label="Search the log" placeholder="Search" value={query} onChange={setQuery} />
      </div>
      {view === 'system' ? <SystemLog query={query} /> : <Tasks key={view} onlyFailed={view === 'failed'} query={query} />}
    </div>
  )
}
