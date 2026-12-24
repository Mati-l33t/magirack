import { useEffect, useState } from 'react'
import type { CSSProperties } from 'react'
import { source } from '../data/source'
import type { Attention, PastAlert } from '../data/types'
import { useApp } from '../state/app'
import { openMoment, reachesBack } from '../state/replay'
import { leaveDevice, openPage, openRoute, openSettings } from '../state/route'
import { useTelemetry } from '../state/telemetry'
import { useMutedAttention, useRackAttention } from '../state/useAttention'
import { useNow } from '../state/useNow'
import { useRequest } from '../state/useRequest'
import { clock, count, date, moment, span } from './format'
import { AlertIcon, BackIcon, BellIcon, CheckIcon, ChevronIcon, HistoryIcon, SettingsIcon } from './icons'

const DAY = 86_400
const STRIP_DAYS = 30
const YEAR_DAYS = 365
const REFRESH_SECONDS = 30

const MUTES = [
  { hours: 24, name: 'For a day' },
  { hours: 7 * 24, name: 'For a week' },
  { hours: 0, name: 'Until it is solved' },
]

/** Runs a change and keeps the reason when it fails. */
function useChange() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const run = async (change: () => Promise<void>) => {
    setBusy(true)
    setError(null)
    try {
      await change()
    } catch (problem) {
      setError((problem as Error).message)
    }
    setBusy(false)
  }
  return { busy, error, run }
}

function Current({ item: { id, level, title, page, since } }: { item: Attention }) {
  const [muting, setMuting] = useState(false)
  const { busy, error, run } = useChange()
  const now = useNow()
  return (
    <li className="alert-card" data-level={level}>
      <button type="button" className="alert-open" onClick={() => openPage(page)}>
        <AlertIcon />
        <span>
          <strong>{title}</strong>
          <small>
            Since {moment(since)}, {span(now - since)}
          </small>
        </span>
        <ChevronIcon />
      </button>
      <div className="alert-actions">
        {muting ? (
          MUTES.map(({ hours, name }) => (
            <button key={hours} type="button" className="button" disabled={busy} onClick={() => run(() => source.muteAlert(id, hours))}>
              {name}
            </button>
          ))
        ) : (
          <button type="button" className="button" onClick={() => setMuting(true)}>
            <BellIcon crossed />
            Mute
          </button>
        )}
      </div>
      {error && <p className="problem">{error}</p>}
    </li>
  )
}

function Muted({ item: { id, title, muted } }: { item: Attention }) {
  const { busy, error, run } = useChange()
  return (
    <li className="alert-card" data-level="muted">
      <div className="alert-open">
        <BellIcon crossed />
        <span>
          <strong>{title}</strong>
          <small>{error ?? (muted?.until ? `Hidden until ${moment(muted.until)}` : 'Hidden until it is solved')}</small>
        </span>
        <button type="button" className="button" disabled={busy} onClick={() => run(() => source.unmuteAlert(id))}>
          Show again
        </button>
      </div>
    </li>
  )
}

const midnight = (seconds: number) => new Date(seconds * 1000).setHours(0, 0, 0, 0) / 1000

/** One bar for each of the last days, as high as the number of alerts that began on it. */
function Strip({ alerts }: { alerts: PastAlert[] }) {
  const today = midnight(useNow())
  const days = Array.from({ length: STRIP_DAYS }, (_, index) => {
    // Days are not always 24 hours long.
    const start = midnight(today - (STRIP_DAYS - 1 - index) * DAY + DAY / 2)
    const begun = alerts.filter(({ startedAt }) => midnight(startedAt) === start)
    return { start, begun, level: begun.some(({ level }) => level === 'failed') ? 'failed' : begun.length > 0 ? 'warning' : 'none' }
  })
  const most = Math.max(3, ...days.map(({ begun }) => begun.length))
  const total = days.reduce((sum, { begun }) => sum + begun.length, 0)
  const calm = days.filter(({ begun }) => begun.length === 0).length
  return (
    <section className="card alert-strip">
      <div>
        <strong>{total === 0 ? 'No alerts' : `${count(total)} ${total === 1 ? 'alert' : 'alerts'}`}</strong>
        <small>
          Last {STRIP_DAYS} days{total > 0 && `, ${calm} without any`}
        </small>
      </div>
      <div role="img" aria-label={`Alerts of the last ${STRIP_DAYS} days`}>
        {days.map(({ start, begun, level }) => (
          <span key={start} data-tip={`${date(start)}: ${begun.length === 0 ? 'no alerts' : begun.length === 1 ? begun[0].title : `${begun.length} alerts`}`}>
            <i data-level={level} style={{ '--level': begun.length / most } as CSSProperties} />
          </span>
        ))}
      </div>
    </section>
  )
}

function Earlier({ alerts }: { alerts: PastAlert[] }) {
  const days = new Map<number, PastAlert[]>()
  for (const alert of alerts) {
    const day = midnight(alert.startedAt)
    days.set(day, [...(days.get(day) ?? []), alert])
  }
  return [...days].map(([day, list]) => (
    <section key={day} className="alert-day">
      <h4>{date(day)}</h4>
      <ul>
        {list.map(({ id, level, title, device, startedAt, endedAt }) => (
          <li key={id}>
            <span className="status" data-status={level}>
              {device && <small>{device}</small>}
              {title}
            </span>
            <small>
              {clock(startedAt)}, {span((endedAt ?? startedAt) - startedAt)}
            </small>
            {reachesBack(startedAt) && (
              <button
                type="button"
                className="icon-button"
                aria-label={`Show the rack at this time: ${title}`}
                data-tip="Show the rack at this time"
                onClick={() => {
                  openRoute(null)
                  openMoment(startedAt)
                }}
              >
                <HistoryIcon />
              </button>
            )}
          </li>
        ))}
      </ul>
    </section>
  ))
}

/** What needs a look now, what is muted, and what happened before. */
export function AlertsPage() {
  const open = useApp((state) => state.alerts)
  return open && <OpenAlerts />
}

function OpenAlerts() {
  const ready = useTelemetry((state) => state.ready)
  const empty = useTelemetry((state) => Boolean(state.problem?.setup))
  const current = useRackAttention()
  const muted = useMutedAttention()
  const [days, setDays] = useState(STRIP_DAYS)
  const { data, error } = useRequest(
    `alerts ${days}`,
    () => source.pastAlerts(Date.now() / 1000 - days * DAY, Date.now() / 1000),
    REFRESH_SECONDS,
  )
  const earlier = data?.filter(({ endedAt }) => endedAt !== null)

  useEffect(() => {
    const leave = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !event.defaultPrevented && useApp.getState().settings === null) leaveDevice()
    }
    document.addEventListener('keydown', leave)
    return () => document.removeEventListener('keydown', leave)
  }, [])

  const summary = [current.length > 0 ? `${current.length} now` : 'Everything is fine', muted.length > 0 && `${muted.length} muted`]
  return (
    <article className="page glass" aria-label="Alerts">
      <header>
        <button type="button" className="icon-button" aria-label="Back" onClick={leaveDevice}>
          <BackIcon />
        </button>
        <span className="page-icon" data-online={ready ? current.length === 0 : undefined}>
          <BellIcon />
        </span>
        <div>
          <h2>Alerts</h2>
          <p>{ready ? summary.filter(Boolean).join(', ') : empty ? 'Nothing is connected yet' : 'Waiting for data'}</p>
        </div>
        <button type="button" className="button alert-settings" onClick={() => openSettings('alerts')}>
          <SettingsIcon />
          Messages
        </button>
      </header>
      <div className="page-body">
        {ready && (
          <ul className="alert-cards" aria-label="Now">
            {current.map((item) => (
              <Current key={item.id} item={item} />
            ))}
            {current.length === 0 && (
              <li className="alert-card" data-level="none">
                <div className="alert-open">
                  <CheckIcon />
                  <strong>Nothing needs your attention</strong>
                </div>
              </li>
            )}
            {muted.map((item) => (
              <Muted key={item.id} item={item} />
            ))}
          </ul>
        )}
        {data && <Strip alerts={data} />}
        {error && <p className="problem">{error}</p>}
        {earlier && (
          <section>
            <div className="section-title">
              <h3>Earlier</h3>
              <p>{earlier.length > 0 ? `${count(earlier.length)} solved` : ''}</p>
            </div>
            {earlier.length > 0 ? <Earlier alerts={earlier} /> : <p className="empty">No solved alerts in this time.</p>}
            {days < YEAR_DAYS && (
              <button type="button" className="button" onClick={() => setDays(YEAR_DAYS)}>
                Show the last year
              </button>
            )}
          </section>
        )}
      </div>
    </article>
  )
}
