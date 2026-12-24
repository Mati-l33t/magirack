import type { Attention } from '../data/types'
import { useApp } from '../state/app'
import type { DeviceId, IntegrationId } from '../state/app'
import { useServers } from '../state/hosts'
import { deviceOfPage, isServer } from '../state/route'
import { useAttention } from '../state/useAttention'
import { DeviceIcon } from './DeviceIcon'
import { MarkedNav } from './MarkedNav'

const INTEGRATIONS: { id: IntegrationId; name: string }[] = [
  { id: 'nas', name: 'OMV' },
  { id: 'firewall', name: 'pfSense' },
  { id: 'switch', name: 'Switch' },
  { id: 'ups', name: 'UPS' },
]

/** The most important thing that needs a look. All servers count as one device. */
function levelOf(device: DeviceId | null, items: Attention[]) {
  if (device === null) return undefined
  return items.find(({ page }) => {
    const other = deviceOfPage(page)
    return other !== null && (isServer(device) ? isServer(other) : other === device)
  })?.level
}

/** The rack and the pages of its devices. */
export function DeviceNav() {
  const { selected, lastServer, select, board, integrations } = useApp()
  const servers = useServers()
  const attention = useAttention()
  // All servers share one button. Their pages lead from one to the next.
  const server = lastServer && servers.includes(lastServer) ? lastServer : servers[0]
  const devices: { id: DeviceId | null; name: string }[] = [
    { id: null, name: 'Rack' },
    { id: server, name: 'Proxmox' },
    ...INTEGRATIONS.filter(({ id }) => integrations[id]),
  ]
  return (
    <MarkedNav className="views glass" label="Devices">
      {devices.map(({ id, name }) => {
        const level = levelOf(id, attention)
        return (
          <button key={name} type="button" aria-current={selected === id && board === null} onClick={() => select(id)}>
            <span className="view-icon">
              <DeviceIcon device={id} />
              {level && <i data-level={level} />}
            </span>
            {name}
            {level && <span className="visually-hidden">, needs attention</span>}
          </button>
        )
      })}
    </MarkedNav>
  )
}
