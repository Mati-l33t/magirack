import type { FirewallNetwork, Telemetry } from '../../../data/types'
import { useAttention } from '../../../state/useAttention'
import { AttentionList } from '../../Attention'
import { Facts } from '../../Facts'
import { bytes, count, duration, megabits, milliseconds, percent } from '../../format'
import { Meter } from '../../Meter'
import { RecordedChart, RecordingToolbar } from '../../RecordedChart'
import { openSettings } from '../../../state/route'
import { useIsOwner } from '../../../state/session'
import { ChevronIcon } from '../../icons'
import { useRecording } from '../../useRecording'
import { DynamicNames, Gateways } from './Gateways'
import { Silence } from './Reported'
import { useFirewall } from './useFirewall'

const download = ({ firewall }: Telemetry) => firewall?.download ?? null
const upload = ({ firewall }: Telemetry) => firewall?.upload ?? null
const blocked = ({ firewall }: Telemetry) => firewall?.blockedPerMinute ?? null

const delay = ({ firewall }: Telemetry) => firewall?.details?.gateways[0]?.delay ?? null

const whole = (value: number) => count(Math.round(value))

function Networks({ networks }: { networks: FirewallNetwork[] }) {
  return (
    <section>
      <div className="section-title">
        <h3>Networks</h3>
      </div>
      <table className="wide-first">
        <thead>
          <tr>
            <th scope="col">Network</th>
            <th scope="col">Received</th>
            <th scope="col">Sent</th>
            <th scope="col" className="optional">
              Blocked per minute
            </th>
            <th scope="col" className="optional">
              Devices
            </th>
            <th scope="col">State</th>
          </tr>
        </thead>
        <tbody>
          {networks.map(({ name, device, addresses, internet, up, speed, devices, received, sent, blockedPerMinute, errors }) => (
            <tr key={device}>
              <th scope="row">
                {name}
                <small>{[internet && 'Internet', ...addresses, device].filter(Boolean).join(', ')}</small>
              </th>
              <td>{received === null ? '–' : megabits(received)}</td>
              <td>{sent === null ? '–' : megabits(sent)}</td>
              <td className="optional">{blockedPerMinute === null ? '–' : count(Math.round(blockedPerMinute))}</td>
              <td className="optional">{internet || devices === 0 ? '–' : count(devices)}</td>
              <td>
                <span className="status" data-status={up ? 'ok' : 'unknown'}>
                  {up ? 'Up' : 'Down'}
                </span>
                {up && speed > 0 && <small>{megabits(speed)}</small>}
                {errors > 0 && <small className="breaking">{count(errors)} damaged packets</small>}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  )
}

/** Leads to the program that makes the rest of the page possible. */
function MoreOffer() {
  return (
    <button type="button" className="card more-offer" onClick={() => openSettings('pfsense')}>
      <span>
        <strong>See more of pfSense</strong>
        <small>The firewall log, the delay of your internet, VPN, dynamic DNS and names for your devices</small>
      </span>
      <ChevronIcon />
    </button>
  )
}

export function FirewallOverview() {
  const { details, cpu, memoryUsed, memoryTotal, states, statesLimit, newPerMinute, uptime, networks } = useFirewall()
  const recording = useRecording('firewall')
  const owner = useIsOwner()
  const attention = useAttention().filter(({ page, id }) => page.startsWith('/firewall') && id !== 'firewall')
  const used = states / (statesLimit || 1)
  return (
    <>
      {attention.length > 0 && (
        <section aria-label="Needs attention">
          <AttentionList items={attention} />
        </section>
      )}
      {details ? <Silence details={details} /> : owner && <MoreOffer />}
      {details && <Gateways gateways={details.gateways} />}
      <RecordingToolbar recording={recording} />
      <div className="halves">
        <div className="card">
          <RecordedChart recording={recording} value="download" label="Download" read={download} format={megabits} />
        </div>
        <div className="card">
          <RecordedChart recording={recording} value="upload" label="Upload" read={upload} format={megabits} />
        </div>
        <div className="card">
          <RecordedChart recording={recording} value="blocked" label="Blocked per minute" read={blocked} format={whole} />
        </div>
        {details && details.gateways.length > 0 && (
          <div className="card">
            <RecordedChart recording={recording} value="delay" label="Delay to the internet" read={delay} format={milliseconds} />
          </div>
        )}
        <div className="card stack">
          {cpu !== null && <Meter label="Processor" value={percent(cpu)} ratio={cpu} />}
          {memoryUsed !== null && memoryTotal !== null && (
            <Meter label={`Memory, ${bytes(memoryUsed)} of ${bytes(memoryTotal)}`} value={percent(memoryUsed / memoryTotal)} ratio={memoryUsed / memoryTotal} />
          )}
          <Meter label={`Open connections, ${count(states)} of ${count(statesLimit)}`} value={percent(used)} ratio={used} />
          <Facts
            items={[
              ['New per minute', newPerMinute === null ? null : count(Math.round(newPerMinute))],
              ['Uptime', duration(uptime)],
            ]}
          />
        </div>
      </div>
      <Networks networks={networks} />
      {details && <DynamicNames names={details.dynamicNames} />}
    </>
  )
}
