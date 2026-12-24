import type { Telemetry } from '../../../data/types'
import { findHost, useHost } from '../../../state/hosts'
import { useAttention } from '../../../state/useAttention'
import { AttentionList } from '../../Attention'
import { Facts } from '../../Facts'
import { bytes, count, degrees, duration, megabits, percent, rotations, watts } from '../../format'
import { Guests } from '../../Guests'
import { HeatMeter } from '../../Meter'
import { RangePicker } from '../../RangePicker'
import { RecordedChart } from '../../RecordedChart'
import { TrendChart } from '../../TrendChart'
import { useRecording } from '../../useRecording'
import { useTrend } from '../../useTrend'

function Charts() {
  const host = useHost()
  const { error, ...trend } = useTrend(null)
  const recording = useRecording(host.id)
  const hottest = (sample: Telemetry) => {
    const temperatures = findHost(sample, host.id)?.cpuTemperatures ?? []
    return temperatures.length > 0 ? Math.max(...temperatures) : null
  }
  const hasNetwork = trend.samples.some(({ received }) => received !== null)
  const hasSensors = host.cpuTemperatures.length > 0 || host.fanSpeeds.length > 0
  return (
    <section>
      <div className="toolbar">
        <RangePicker />
        {error && <p className="problem">{error}</p>}
      </div>
      <div className="columns">
        <div className="card">
          <TrendChart {...trend} label="Processor" read={({ cpu }) => cpu} format={percent} max={1} now={host.cpu} />
        </div>
        <div className="card">
          <TrendChart
            {...trend}
            label="Memory"
            read={({ memoryUsed }) => memoryUsed}
            format={bytes}
            max={host.memoryTotal}
            now={host.memoryUsed}
          />
        </div>
        {hasNetwork && (
          <>
            <div className="card">
              <TrendChart {...trend} label="Received" read={({ received }) => received} format={megabits} />
            </div>
            <div className="card">
              <TrendChart {...trend} label="Sent" read={({ sent }) => sent} format={megabits} />
            </div>
          </>
        )}
        {host.cpuTemperatures.length > 0 && (
          <div className="card">
            <RecordedChart recording={recording} value="temperature" label="Hottest CPU" read={hottest} format={degrees} max={100} />
          </div>
        )}
        {host.power !== null && (
          <div className="card">
            <RecordedChart recording={recording} value="power" label="Power" read={(sample) => findHost(sample, host.id)?.power ?? null} format={watts} />
          </div>
        )}
        {hasSensors && (
          <div className="card stack">
            {host.cpuTemperatures.map((temperature, index) => (
              <HeatMeter
                key={index}
                label={host.cpuTemperatures.length > 1 ? `CPU ${index + 1} temperature` : 'CPU temperature'}
                temperature={temperature}
              />
            ))}
            {host.fanSpeeds.length > 0 && <Facts items={[['Fastest fan', rotations(Math.max(...host.fanSpeeds))]]} />}
          </div>
        )}
      </div>
    </section>
  )
}

export function Overview() {
  const host = useHost()
  const attention = useAttention().filter((item) => item.host === host.id)
  return (
    <>
      {attention.length > 0 && (
        <section aria-label="Needs attention">
          <AttentionList items={attention} />
        </section>
      )}
      <Charts />
      <Facts
        items={[
          ['Model', host.model],
          ['Processor', host.processor],
          ['Power', host.power === null ? null : `${count(host.power)} W`],
          ['Uptime', duration(host.uptime)],
          ['Proxmox VE', host.version],
        ]}
      />
      <Guests />
    </>
  )
}
