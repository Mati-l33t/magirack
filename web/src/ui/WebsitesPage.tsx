import { useState } from 'react'
import type { CSSProperties } from 'react'
import { source } from '../data/source'
import type { RecordedPoint, Website } from '../data/types'
import { useApp } from '../state/app'
import { useTelemetry } from '../state/telemetry'
import { useNow } from '../state/useNow'
import { useRequest } from '../state/useRequest'
import { appsOf, isSameSite } from '../state/websites'
import { AppIcon } from './AppIcon'
import { availability, date, milliseconds, moment, span, weekday } from './format'
import { ExternalIcon, GlobeIcon } from './icons'
import { PanelPage } from './PanelPage'
import { Segments } from './Segments'

const DAY = 86_400
const REFRESH_SECONDS = 60

const PERIODS = [
  { id: 'day', name: 'Day', days: 1, bars: 48, text: 'in the last 24 hours' },
  { id: 'week', name: 'Week', days: 7, bars: 42, text: 'in the last 7 days' },
  { id: 'month', name: 'Month', days: 30, bars: 30, text: 'in the last 30 days' },
] as const
type Period = (typeof PERIODS)[number]

const mean = (values: number[]) => (values.length === 0 ? null : values.reduce((total, value) => total + value, 0) / values.length)

/** Splits the recording into bars. One without any data is null. */
function barsOf(points: RecordedPoint[], { days, bars }: Period, now: number) {
  const step = (days * DAY) / bars
  const first = now - days * DAY
  const values = Array.from({ length: bars }, (): number[] => [])
  for (const { time, up } of points) {
    if (up !== undefined) values[Math.floor((time - first) / step)]?.push(up)
  }
  return values.map((list, index) => ({ start: first + index * step, up: mean(list) }))
}

/** How long the page worked, as one bar for each part of the period. */
function Uptime({ website, period }: { website: Website; period: Period }) {
  const { data, error } = useRequest(`uptime ${website.id} ${period.id}`, () => source.recorded(`website/${website.id}`, period.id), REFRESH_SECONDS)
  const now = Math.floor(useNow() / REFRESH_SECONDS) * REFRESH_SECONDS
  const points = data ?? []
  const share = mean(points.flatMap(({ up }) => up ?? []))
  const begin = points.find(({ up }) => up !== undefined)?.time ?? now
  const isShort = now - begin < period.days * DAY * 0.85
  const text = share === null ? (data ? 'Nothing recorded yet' : 'Loading') : `Up ${availability(share)} ${isShort ? `since ${moment(begin)}` : period.text}`
  return (
    <div className="uptime">
      <div role="img" aria-label={text} style={{ '--bars': period.bars } as CSSProperties}>
        {barsOf(points, period, now).map(({ start, up }, index) => (
          <span key={index} data-tip={`${weekday(start)}: ${up === null ? 'nothing recorded' : up === 1 ? 'no problem' : `up ${availability(up)}`}`}>
            <i data-known={up !== null} style={{ '--down': up === null ? 0 : 1 - up } as CSSProperties} data-down={up !== null && up < 1} />
          </span>
        ))}
      </div>
      <small>{error ?? text}</small>
    </div>
  )
}

function certificateText({ ends, trusted }: NonNullable<Website['certificate']>, now: number) {
  if (ends <= now) return `Certificate ran out on ${date(ends)}`
  if (!trusted) return 'Browsers do not accept the certificate'
  return `Certificate for ${span(ends - now)}`
}

function WebsiteCard({ website, period }: { website: Website; period: Period }) {
  const icon = useTelemetry(({ current }) => appsOf(current).find(({ url }) => isSameSite(url, website.address))?.icon ?? '')
  const now = useNow()
  const { name, address, problem, delay, certificate } = website
  return (
    <li className="card website" data-level={problem ? 'failed' : (certificate?.health ?? 'ok')}>
      <a href={address} target="_blank" rel="noopener noreferrer">
        <AppIcon icon={icon} />
        <span>
          <strong>{name}</strong>
          <small>{address.replace(/^https?:\/\//, '').replace(/\/$/, '')}</small>
        </span>
        <ExternalIcon />
      </a>
      <p>
        <span className="status" data-status={problem ? 'failed' : delay === null ? 'unknown' : 'ok'}>
          {problem ? `${problem.title} since ${moment(problem.since)}` : delay === null ? 'Checking' : `Answers in ${milliseconds(delay)}`}
        </span>
        {certificate && !problem && (
          <span className="website-certificate" data-level={certificate.health}>
            {certificateText(certificate, now)}
          </span>
        )}
      </p>
      <Uptime website={website} period={period} />
    </li>
  )
}

/** The pages that have to work, those with a problem first. */
export function WebsitesPage() {
  const open = useApp((state) => state.panel === 'websites')
  return open && <OpenWebsites />
}

function OpenWebsites() {
  const ready = useTelemetry((state) => state.ready)
  const empty = useTelemetry((state) => Boolean(state.problem?.setup))
  const websites = useTelemetry((state) => state.current.websites)
  const [chosen, setChosen] = useState<Period['id']>('day')
  const period = PERIODS.find(({ id }) => id === chosen) ?? PERIODS[0]
  const down = websites.filter(({ problem }) => problem).length
  const sorted = websites.toSorted((a, b) => Number(b.problem !== null) - Number(a.problem !== null) || a.name.localeCompare(b.name))
  const summary = down > 0 ? `${down} of ${websites.length} down` : websites.length === 1 ? 'Works' : `All ${websites.length} work`
  return (
    <PanelPage
      title="Websites"
      detail={websites.length > 0 ? summary : ready || empty ? 'None yet' : 'Waiting for data'}
      icon={<GlobeIcon />}
      fine={websites.length > 0 ? down === 0 : undefined}
      settings="websites"
      settingsName="Change"
    >
      {websites.length > 0 && (
        <>
          <div className="toolbar">
            <Segments label="Period" options={[...PERIODS]} value={chosen} onChange={setChosen} />
          </div>
          <ul className="websites">
            {sorted.map((website) => (
              <WebsiteCard key={website.id} website={website} period={period} />
            ))}
          </ul>
        </>
      )}
      {websites.length === 0 && (ready || empty) && <p className="empty">Add the pages that MagiRack should watch in the settings.</p>}
    </PanelPage>
  )
}
