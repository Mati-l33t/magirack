import { useRef, useState } from 'react'
import { source } from '../../../data/source'
import type { NasStatus, NasStop } from '../../../data/types'
import { openMoment, reachesBack } from '../../../state/replay'
import { findNas, TRUENAS, useNas, useNasId, useNasSystem } from '../../../state/nas'
import { numberOf } from '../../../state/route'
import { useTelemetry } from '../../../state/telemetry'
import { useNow } from '../../../state/useNow'
import { useRequest } from '../../../state/useRequest'
import { bytes, degrees, percent, span, weekday } from '../../format'
import { AlertIcon, ChevronIcon, CloseIcon, HistoryIcon } from '../../icons'
import { LogView } from '../../LogView'
import { NasUpdate } from '../../settings/NasUpdate'

const STOPS_REFRESH_SECONDS = 30
/** A freeze opens by itself while it is this fresh, in seconds. */
const FRESH = 2 * 86_400

/** How busy the NAS was in the last recorded minutes before it went down. */
function LastValues({ time }: { time: number }) {
  const id = useNasId()
  const { data } = useRequest(`nas before ${time}`, () => source.moments(Math.floor(time / 60 - 3) * 60, 60, 4))
  const nas = data
    ?.filter((sample) => sample !== null && sample.time <= time + 60)
    .map((sample) => sample && findNas(sample, id))
    .findLast((state): state is NasStatus => Boolean(state && !state.problem))
  if (!nas) return null
  const values = [
    ['Processor', nas.cpu === null ? null : percent(nas.cpu)],
    ['Memory', nas.memoryTotal > 0 ? `${bytes(nas.memoryUsed)} of ${bytes(nas.memoryTotal)}` : null],
    ['Temperature', nas.temperature === null ? null : degrees(nas.temperature)],
  ]
  return (
    <dl className="last-values">
      {values.map(
        ([name, value]) =>
          value && (
            <div key={name}>
              <dt>{name}</dt>
              <dd>{value}</dd>
            </div>
          ),
      )}
    </dl>
  )
}

function Stop({ stop, first, onShow }: { stop: NasStop; first: boolean; onShow: () => void }) {
  const { stoppedAt, backAt, signs } = stop
  const now = useNow()
  const fresh = first && now - backAt < FRESH
  const [open, setOpen] = useState(fresh)
  return (
    <li className="alert-card stop" data-level={fresh ? 'warning' : 'muted'}>
      <button type="button" className="alert-open" aria-expanded={open} onClick={() => setOpen(!open)}>
        <AlertIcon />
        <span>
          <strong>Went down without a shutdown</strong>
          <small>
            {weekday(stoppedAt)}, back after {span(backAt - stoppedAt)}
            {!open && signs.length > 0 && `. ${signs[0].title}`}
          </small>
        </span>
        <ChevronIcon />
      </button>
      {open && (
        <div className="stop-body">
          <LastValues time={stoppedAt} />
          {signs.map(({ title, hint, count, line }) => (
            <section key={title}>
              <h4>
                {title}
                {count > 1 && <small>{count} times</small>}
              </h4>
              <p>{hint}</p>
              <code>{line.text}</code>
            </section>
          ))}
          {signs.length === 0 && (
            <p>
              The log names no reason. That often means the power was gone or the hardware stopped at once, so look at the power supply, the
              memory and the temperature.
            </p>
          )}
          <div className="stop-actions">
            <button type="button" className="button" onClick={onShow}>
              Show the last lines
            </button>
            {reachesBack(stoppedAt) && (
              <button type="button" className="button" onClick={() => openMoment(stoppedAt)}>
                <HistoryIcon />
                Go back to that time
              </button>
            )}
          </div>
        </div>
      )}
    </li>
  )
}

/** Tells between two lines that the NAS was off. */
function Gap({ stops, from, to }: { stops: NasStop[]; from: number; to: number }) {
  const stop = stops.find(({ stoppedAt, backAt }) => backAt > from && stoppedAt < to && backAt <= to + 1 && stoppedAt >= from - 1)
  if (!stop) return null
  return (
    <li className="log-gap" data-clean={stop.clean}>
      {stop.clean ? 'Shut down' : 'Went down without a shutdown'}, back after {span(stop.backAt - stop.stoppedAt)}
    </li>
  )
}

function Outdated() {
  const id = numberOf(useNasId())
  const { data } = useRequest('nas', source.nas)
  if (data?.servers.find((server) => server.id === id)?.trueNAS) return <p className="empty">The user of MagiRack may not read the audit log of TrueNAS. It needs the role Readonly Admin.</p>
  return data && <NasUpdate commands={data.commands} device="NAS" />
}

export function NasLogs() {
  const system = useNasSystem()
  const [until, setUntil] = useState<number | null>(null)
  const past = useTelemetry((state) => state.past)
  const id = useNasId()
  const { name, problem, logs } = useNas()
  const outdated = !past && name !== '' && !problem && !logs
  const { data } = useRequest(`${id} stops`, () => source.nasStops(id), STOPS_REFRESH_SECONDS)
  const log = useRef<HTMLDivElement>(null)

  const stops = data ?? []
  const crashes = stops.filter(({ clean }) => !clean)
  const showLast = ({ stoppedAt }: NasStop) => {
    setUntil(stoppedAt + 2)
    // Only the page scrolls. The log is the last part of it.
    const page = log.current?.parentElement
    page?.scrollTo({ top: page.scrollHeight, behavior: 'smooth' })
  }

  // Lines from before may still be there, for example after the program was replaced by an old one.
  const { data: known } = useRequest(`${id} log any`, () => source.nasLog(id, { level: 7, search: '', limit: 1 }))
  if (outdated && known?.length === 0) return <Outdated />
  return (
    <>
      {crashes.length > 0 && (
        <ul className="alert-cards">
          {crashes.map((stop, index) => (
            <Stop key={stop.id} stop={stop} first={index === 0} onShow={() => showLast(stop)} />
          ))}
        </ul>
      )}
      <div ref={log} className="log-place">
        <LogView
          id={id}
          label={system === TRUENAS ? 'Activity of TrueNAS' : 'System log'}
          load={(query) => source.nasLog(id, query)}
          until={until}
          between={(from, to) => <Gap stops={stops} from={from} to={to} />}
        >
          {until !== null && !past && (
            <button type="button" className="button log-until" onClick={() => setUntil(null)}>
              Until {weekday(until)}
              <CloseIcon />
            </button>
          )}
        </LogView>
      </div>
    </>
  )
}
