import { Fragment, useLayoutEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import type { LogLine, LogQuery } from '../data/types'
import { useTelemetry } from '../state/telemetry'
import { useRequest } from '../state/useRequest'
import { useSettled } from '../state/useSettled'
import { date } from './format'
import { SearchField } from './SearchField'
import { Segments } from './Segments'
import type { Choice } from './Segments'

const REFRESH_SECONDS = 4
/** Lines of the first request, and of every step further back. */
const PART = 400
const MOST = 5000
/** Close enough to the end to keep following new lines. */
const FOLLOW_DISTANCE = 40

type Level = 'all' | 'warning' | 'failed'

const LEVELS: Choice<Level>[] = [
  { id: 'all', name: 'All' },
  { id: 'warning', name: 'Warnings' },
  { id: 'failed', name: 'Errors' },
]
const LEAST: Record<Level, number> = { all: 7, warning: 4, failed: 3 }

const levelOf = ({ level }: LogLine): Level => (level <= LEAST.failed ? 'failed' : level <= LEAST.warning ? 'warning' : 'all')
const seconds = ({ time }: LogLine) => time / 1e6
const exactClock = (line: LogLine) => new Date(line.time / 1000).toLocaleTimeString('en-GB')
const keyOf = ({ time, source, text }: LogLine) => `${time} ${source} ${text}`

interface LinesProps {
  label: string
  lines: LogLine[]
  /** Something to say between two lines, by their times in seconds. */
  between?: (from: number, to: number) => ReactNode
  /** Loads older lines. It is left out when there are no more. */
  onEarlier?: () => void
}

function Lines({ label, lines, between, onEarlier }: LinesProps) {
  const box = useRef<HTMLDivElement>(null)
  const follows = useRef(true)
  const height = useRef(0)
  /** The log of a single container names no source. */
  const named = lines.some(({ source }) => source)

  useLayoutEffect(() => {
    const element = box.current
    if (!element) return
    if (follows.current) element.scrollTop = element.scrollHeight
    // Older lines are added above, and the ones in view stay where they are.
    else if (element.scrollTop < FOLLOW_DISTANCE) element.scrollTop += element.scrollHeight - height.current
    height.current = element.scrollHeight
  }, [lines])

  return (
    <div
      ref={box}
      className="log-lines"
      tabIndex={0}
      role="region"
      aria-label={label}
      onScroll={({ currentTarget: { scrollHeight, scrollTop, clientHeight } }) => {
        follows.current = scrollHeight - scrollTop - clientHeight < FOLLOW_DISTANCE
      }}
    >
      {onEarlier && (
        <button type="button" className="button" onClick={onEarlier}>
          Show earlier lines
        </button>
      )}
      <ol data-named={named}>
        {lines.map((line, index) => {
          const previous = lines[index - 1]
          return (
            <Fragment key={keyOf(line)}>
              {previous && between?.(seconds(previous), seconds(line))}
              {(!previous || date(seconds(previous)) !== date(seconds(line))) && <li className="log-day">{date(seconds(line))}</li>}
              <li data-level={levelOf(line)}>
                <time>{exactClock(line)}</time>
                {named && <strong>{line.source}</strong>}
                <span>{line.text}</span>
              </li>
            </Fragment>
          )
        })}
      </ol>
    </div>
  )
}

interface LogViewProps {
  /** Tells apart what is loaded, for example "nas". */
  id: string
  label: string
  load: (query: LogQuery) => Promise<LogLine[]>
  /** Shows only lines from before this time, in seconds. */
  until?: number | null
  between?: LinesProps['between']
  /** Further choices next to the search. */
  children?: ReactNode
}

/** A log that follows new lines, with a choice of levels and a search. */
export function LogView({ id, label, load, until = null, between, children }: LogViewProps) {
  const [level, setLevel] = useState<Level>('all')
  const [query, setQuery] = useState('')
  const search = useSettled(query)
  const pastTime = useTelemetry(({ past, current }) => (past ? current.time : null))

  const end = pastTime ?? until
  const place = `${id} ${level} ${search} ${end}`
  const [part, setPart] = useState({ place, limit: PART })
  const limit = part.place === place ? part.limit : PART
  const { data, error } = useRequest(
    `log ${limit} ${place}`,
    () => load({ before: end === null ? undefined : end * 1e6, level: LEAST[level], search, limit }),
    end === null ? REFRESH_SECONDS : undefined,
  )
  // The lines from before stay until the new ones are there.
  const [shown, setShown] = useState<{ lines: LogLine[]; place: string } | null>(null)
  if (data && data !== shown?.lines) setShown({ lines: data, place })
  const lines = shown?.lines ?? []

  return (
    <div className="log-view">
      <div className="toolbar">
        <Segments label="Lines" options={LEVELS} value={level} onChange={setLevel} />
        <SearchField label="Search the log" placeholder="Search" value={query} onChange={setQuery} />
        {children}
      </div>
      {lines.length > 0 ? (
        <Lines
          key={shown?.place}
          label={label}
          lines={lines}
          between={between}
          onEarlier={lines.length >= limit && limit < MOST ? () => setPart({ place, limit: Math.min(MOST, limit + 2 * PART) }) : undefined}
        />
      ) : (
        <p className="empty">
          {error ?? (!shown ? 'Loading the log' : search || level !== 'all' ? 'Nothing matches this search.' : end === null ? 'There are no lines yet.' : 'There are no lines from this time.')}
        </p>
      )}
    </div>
  )
}
