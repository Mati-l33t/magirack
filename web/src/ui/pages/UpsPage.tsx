import type { CSSProperties, ReactNode } from 'react'
import { source } from '../../data/source'
import type { LogQuery, Telemetry, UpsStatus } from '../../data/types'
import { useTelemetry } from '../../state/telemetry'
import { useAttention } from '../../state/useAttention'
import { useNow } from '../../state/useNow'
import { useRequest } from '../../state/useRequest'
import { AttentionList } from '../Attention'
import { count, date, degrees, duration, moment, percent, span, volts, watts, weekday } from '../format'
import { PlugIcon, RackIcon } from '../icons'
import { LogView } from '../LogView'
import { PageTabs } from '../PageTabs'
import type { PageSection } from '../PageTabs'
import { RecordedChart, RecordingToolbar } from '../RecordedChart'
import { SpecCard } from '../SpecCard'
import { useRecording } from '../useRecording'

const useUps = () => useTelemetry((state) => state.current.ups) as UpsStatus

const charge = ({ ups }: Telemetry) => ups?.charge ?? null
const load = ({ ups }: Telemetry) => ups?.load ?? null
const power = ({ ups }: Telemetry) => ups?.power ?? null
const voltage = ({ ups }: Telemetry) => ups?.voltage ?? null

/** Voltages that are usual where the mains have about 230 or 120 volts. */
const usualVoltages = (now: number | null) => (now !== null && now > 0 && now < 160 ? { min: 90, max: 140 } : { min: 180, max: 260 })

function End({ icon, name, value, note }: { icon: ReactNode; name: string; value: string; note: string | null }) {
  return (
    <div className="flow-end">
      {icon}
      <strong>{value}</strong>
      <small>{name}</small>
      {note && <small>{note}</small>}
    </div>
  )
}

/** From the mains over the battery to the devices. The light runs where the power flows. */
function PowerFlow({ ups }: { ups: UpsStatus }) {
  const now = useNow()
  const { onBattery, status, health, since, runtime, problem } = ups
  const known = !problem && status !== ''
  const left = runtime === null ? null : `${span(runtime)} left`
  return (
    <section className="card power-flow" data-state={!known ? 'unknown' : onBattery ? 'battery' : 'mains'}>
      <h3 className="status" data-status={known ? health : 'unknown'}>
        {known ? status : 'No answer'}
        {onBattery && since !== null && <small>for {duration(Math.max(1, now - since))}</small>}
      </h3>
      <div className="flow-row">
        <End icon={<PlugIcon />} name="Mains" value={onBattery ? 'Out' : ups.voltage === null ? 'On' : volts(ups.voltage)} note={null} />
        <i className="flow-line" data-runs={known && !onBattery} />
        <div className="flow-battery" style={{ '--level': ups.charge ?? 0 } as CSSProperties}>
          <span>
            <i />
          </span>
          <strong>{ups.charge === null ? 'Battery' : percent(ups.charge)}</strong>
          {left && <small>{left}</small>}
        </div>
        <i className="flow-line" data-runs={known} />
        <End
          icon={<RackIcon />}
          name="Devices"
          value={ups.power !== null ? watts(ups.power) : ups.load !== null ? percent(ups.load) : 'On'}
          note={ups.load === null ? null : ups.power === null ? 'of the limit' : `${percent(ups.load)} load`}
        />
      </div>
      {left && <p>The time left is a guess by the UPS. With an old battery it can be much shorter.</p>}
    </section>
  )
}

const YEAR = 365 * 86_400
const REFRESH_SECONDS = 15

function PowerCuts({ onBattery }: { onBattery: boolean }) {
  const { data: cuts, error } = useRequest(`power cuts ${onBattery}`, source.powerCuts, REFRESH_SECONDS)
  const now = useNow()
  if (!cuts) return error ? <p className="problem">{error}</p> : null
  const recent = cuts.filter(({ startedAt }) => now - startedAt < YEAR).length
  return (
    <section>
      <div className="section-title">
        <h3>Power cuts</h3>
        {recent > 0 && <p>{recent === 1 ? 'One' : count(recent)} in the last year</p>}
      </div>
      {cuts.length === 0 && <p className="empty">None so far. Very short ones can go unnoticed.</p>}
      <ul className="power-cuts">
        {cuts.map(({ startedAt, endedAt, off }) => (
          <li key={startedAt} className="card" data-level={endedAt === null ? 'failed' : off ? 'warning' : undefined}>
            <div>
              <strong>{now - startedAt < YEAR ? weekday(startedAt) : date(startedAt)}</strong>
              <small>{off ? 'The UPS went off before the power was back' : endedAt === null ? 'Not over yet' : 'The battery bridged it'}</small>
            </div>
            <span>{duration(Math.max(1, (endedAt ?? now) - startedAt))}</span>
          </li>
        ))}
      </ul>
    </section>
  )
}

function Overview() {
  const ups = useUps()
  const recording = useRecording('ups')
  const attention = useAttention().filter(({ page }) => page.startsWith('/ups'))
  return (
    <>
      {attention.length > 0 && (
        <section aria-label="Needs attention">
          <AttentionList items={attention} />
        </section>
      )}
      <PowerFlow ups={ups} />
      <RecordingToolbar recording={recording} />
      <div className="halves">
        {ups.power !== null && (
          <div className="card">
            <RecordedChart recording={recording} value="power" label="Power of the devices" read={power} format={watts} />
          </div>
        )}
        {ups.power === null && ups.load !== null && (
          <div className="card">
            <RecordedChart recording={recording} value="load" label="Load" read={load} format={percent} />
          </div>
        )}
        {ups.voltage !== null && (
          <div className="card">
            <RecordedChart recording={recording} value="voltage" label="Mains voltage" read={voltage} format={volts} {...usualVoltages(ups.voltage)} />
          </div>
        )}
        {ups.charge !== null && (
          <div className="card">
            <RecordedChart recording={recording} value="charge" label="Battery" read={charge} format={percent} max={1} />
          </div>
        )}
        <SpecCard
          title="UPS"
          items={[
            ['Model', ups.model],
            ['Read through', ups.via === 'NUT' ? 'NUT' : 'pfSense, with NUT'],
            ['Name in NUT', ups.name],
            ['Temperature', ups.temperature === null ? null : degrees(ups.temperature)],
          ]}
        />
      </div>
      <PowerCuts onBattery={ups.onBattery} />
    </>
  )
}

const Log = () => (
  <div className="log-place">
    <LogView id="ups" label="Log of the UPS" load={(query: LogQuery) => source.firewallLog(query, 'power')} />
  </div>
)

const OVERVIEW: PageSection = { id: '', name: 'Overview', body: Overview }
/** Only the firewall also sends its log. */
const WITH_LOG: PageSection[] = [OVERVIEW, { id: 'log', name: 'Log', body: Log }]

export function UpsPage() {
  const ups = useUps()
  const known = ups.status !== ''
  return (
    <>
      {ups.problem && (
        <p className="page-problem status" data-status="failed" role="status">
          {ups.problem.title}. {known && ups.problem.since > 0 ? `These values are from ${moment(ups.problem.since)}.` : ''}
        </p>
      )}
      {known && ups.via === 'pfSense' && <PageTabs device="ups" label="Battery backup" sections={WITH_LOG} />}
      {known && ups.via === 'NUT' && (
        <div className="page-body">
          <Overview />
        </div>
      )}
      {!known && !ups.problem && <p className="page-body empty">Connecting to the UPS</p>}
    </>
  )
}
