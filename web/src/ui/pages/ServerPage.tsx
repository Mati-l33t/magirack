import { HostContext, useOpenedHost } from '../../state/hosts'
import { serverDevice } from '../../state/route'
import { PageTabs } from '../PageTabs'
import type { PageSection } from '../PageTabs'
import { Backups } from './server/Backups'
import { HostStorage } from './server/HostStorage'
import { Logs } from './server/Logs'
import { Overview } from './server/Overview'
import { System } from './server/System'
import { Updates } from './server/Updates'

const SECTIONS: PageSection[] = [
  { id: '', name: 'Overview', body: Overview },
  { id: 'backups', name: 'Backups', body: Backups },
  { id: 'storage', name: 'Storage', body: HostStorage },
  { id: 'logs', name: 'Logs', body: Logs, ownerOnly: true },
  { id: 'system', name: 'System', body: System },
]

export function ServerPage() {
  const host = useOpenedHost()
  if (!host) return null
  const { id, updates } = host
  // Proxmox does not show its updates to every read-only token.
  const sections = updates === null ? SECTIONS : [...SECTIONS, { id: 'updates', name: 'Updates', body: Updates, count: updates }]
  return (
    <HostContext key={id} value={id}>
      <PageTabs device={serverDevice(id)} label="Proxmox server" sections={sections} />
    </HostContext>
  )
}
