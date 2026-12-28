import type { ReactNode } from 'react'
import type { Attention } from '../data/types'
import { useApp } from '../state/app'
import type { DeviceId, IntegrationId } from '../state/app'
import { useServers } from '../state/hosts'
import { useDockers, useNasServers, useSharedSystem } from '../state/nas'
import { deviceOfPage, isDocker, isNas, isPanelPage, isServer, openPanel } from '../state/route'
import { useTelemetry } from '../state/telemetry'
import { useAttention } from '../state/useAttention'
import { DeviceIcon } from './DeviceIcon'
import { GlobeIcon } from './icons'
import { MarkedNav } from './MarkedNav'

const INTEGRATIONS: { id: IntegrationId; name: string }[] = [
  { id: 'firewall', name: 'pfSense' },
  { id: 'switch', name: 'Switch' },
  { id: 'ups', name: 'UPS' },
]

/** With more buttons they move closer together. */
const ROOMY = 7

const kindOf = (device: DeviceId) => [isServer, isNas, isDocker].find((is) => is(device)) ?? device

/** The most important thing that needs a look. All servers of one kind count as one device. */
function levelOf(device: DeviceId | null, items: Attention[]) {
  if (device === null) return undefined
  return items.find(({ page }) => {
    const other = deviceOfPage(page)
    return other !== null && kindOf(other) === kindOf(device)
  })?.level
}

/** The server that was opened last, or the first one. */
const latest = <Id extends DeviceId>(servers: Id[], last: Id | null) => (last && servers.includes(last) ? last : servers.at(0))

interface NavButtonProps {
  name: string
  icon: ReactNode
  current: boolean
  level: Attention['level'] | undefined
  onOpen: () => void
}

function NavButton({ name, icon, current, level, onOpen }: NavButtonProps) {
  return (
    <button type="button" aria-current={current} onClick={onOpen}>
      <span className="view-icon">
        {icon}
        {level && <i data-level={level} />}
      </span>
      {name}
      {level && <span className="visually-hidden">, needs attention</span>}
    </button>
  )
}

/** The rack, the pages of its devices and the watched websites. */
export function DeviceNav() {
  const { selected, lastServer, lastNas, lastDocker, select, board, panel, integrations } = useApp()
  const hasWebsites = useTelemetry(({ current }) => current.websites.length > 0)
  const attention = useAttention()
  const system = useSharedSystem()
  // All servers of a kind share one button. Their pages lead from one to the next.
  const server = latest(useServers(), lastServer)
  const docker = latest(useDockers(), lastDocker)
  const nas = latest(useNasServers(), lastNas)
  const devices: { id: DeviceId | null; name: string }[] = [
    { id: null, name: 'Rack' },
    ...(server ? [{ id: server, name: 'Proxmox' }] : []),
    ...(docker ? [{ id: docker, name: 'Docker' }] : []),
    ...(nas ? [{ id: nas, name: system }] : []),
    ...INTEGRATIONS.filter(({ id }) => integrations[id]),
  ]
  return (
    <div className="view-bar glass">
      <MarkedNav className="views" label="Devices" crowded={devices.length + Number(hasWebsites) > ROOMY}>
        {devices.map(({ id, name }) => (
          <NavButton
            key={name}
            name={name}
            icon={<DeviceIcon device={id} />}
            current={selected === id && board === null && panel === null}
            level={levelOf(id, attention)}
            onOpen={() => select(id)}
          />
        ))}
        {hasWebsites && (
          <NavButton
            name="Websites"
            icon={<GlobeIcon />}
            current={panel === 'websites'}
            level={attention.find(({ page }) => isPanelPage(page, 'websites'))?.level}
            onOpen={() => openPanel('websites')}
          />
        )}
      </MarkedNav>
    </div>
  )
}
