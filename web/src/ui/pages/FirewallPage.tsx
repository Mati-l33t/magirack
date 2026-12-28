import { useTelemetry } from '../../state/telemetry'
import { moment } from '../format'
import { PageTabs } from '../PageTabs'
import type { PageSection } from '../PageTabs'
import { FirewallDevices } from './firewall/FirewallDevices'
import { FirewallLogs } from './firewall/FirewallLogs'
import { FirewallOverview } from './firewall/FirewallOverview'
import { FirewallSystem } from './firewall/FirewallSystem'
import { FirewallTraffic } from './firewall/FirewallTraffic'
import { FirewallVpn } from './firewall/FirewallVpn'

const VPN: PageSection = { id: 'vpn', name: 'VPN', body: FirewallVpn }
const SECTIONS: PageSection[] = [
  { id: '', name: 'Overview', body: FirewallOverview },
  { id: 'traffic', name: 'Firewall log', body: FirewallTraffic, ownerOnly: true },
  { id: 'devices', name: 'Devices', body: FirewallDevices },
  { id: 'logs', name: 'Logs', body: FirewallLogs, ownerOnly: true },
  { id: 'system', name: 'System', body: FirewallSystem },
]
const WITH_VPN = SECTIONS.toSpliced(3, 0, VPN)

export function FirewallPage() {
  const problem = useTelemetry((state) => state.current.firewall?.problem)
  const known = useTelemetry((state) => Boolean(state.current.firewall?.name))
  const hasVpn = useTelemetry((state) => Boolean(state.current.firewall?.details?.tunnels.length))
  return (
    <>
      {problem && (
        <p className="page-problem status" data-status="failed" role="status">
          {problem.title}. {known ? `These values are from ${moment(problem.since)}.` : ''}
        </p>
      )}
      {known && <PageTabs device="firewall" label="pfSense" sections={hasVpn ? WITH_VPN : SECTIONS} />}
      {!known && !problem && <p className="page-body empty">Connecting to pfSense</p>}
    </>
  )
}
