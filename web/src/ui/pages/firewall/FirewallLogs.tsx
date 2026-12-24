import { useState } from 'react'
import { source } from '../../../data/source'
import type { FirewallTopic, LogQuery } from '../../../data/types'
import { LogView } from '../../LogView'
import { Select } from '../../Select'
import { Reported } from './Reported'

const TOPICS: { id: FirewallTopic; name: string }[] = [
  { id: '', name: 'All topics' },
  { id: 'internet', name: 'Internet and DNS' },
  { id: 'devices', name: 'Devices and DHCP' },
  { id: 'vpn', name: 'VPN' },
  { id: 'access', name: 'Sign-ins' },
  { id: 'power', name: 'Power and UPS' },
  { id: 'system', name: 'System' },
]

export function FirewallLogs() {
  const [topic, setTopic] = useState<FirewallTopic>('')
  return (
    <Reported title="Get the logs of pfSense">
      <div className="log-place">
        <LogView id={`firewall ${topic}`} label="Logs of pfSense" load={(query: LogQuery) => source.firewallLog(query, topic)}>
          <Select label="Topic" options={TOPICS} value={topic} onChange={setTopic} />
        </LogView>
      </div>
    </Reported>
  )
}
