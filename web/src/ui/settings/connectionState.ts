import type { NeighbourId, Problem } from '../../data/types'
import { useApp } from '../../state/app'
import type { SettingsSection } from '../../state/route'
import { useTelemetry } from '../../state/telemetry'

export interface ConnectionState {
  level: 'ok' | 'failed' | 'none'
  text: string
}

const DEVICES: Partial<Record<SettingsSection, NeighbourId>> = { nas: 'nas', pfsense: 'firewall', switch: 'switch', ups: 'ups' }

const NONE: ConnectionState = { level: 'none', text: 'Not connected' }

const stateOf = (problems: (Problem | null)[]): ConnectionState => {
  const silent = problems.filter(Boolean).length
  if (silent > 0) return { level: 'failed', text: problems.length > 1 ? `${silent} of ${problems.length} do not answer` : 'No answer' }
  return { level: 'ok', text: problems.length > 1 ? `${problems.length} servers` : 'Connected' }
}

/** How the connections are doing, by the part of the settings they belong to. Null for the other parts. */
export function useConnectionStates(): (section: SettingsSection) => ConnectionState | null {
  const current = useTelemetry((state) => state.current)
  const lost = useTelemetry((state) => state.problem)
  const integrations = useApp((state) => state.integrations)
  return (section) => {
    if (section === 'proxmox') return lost?.setup || current.hosts.length === 0 ? NONE : stateOf(current.hosts.map(({ problem }) => problem))
    if (section === 'docker') return current.dockers.length === 0 ? NONE : stateOf(current.dockers.map(({ problem }) => problem))
    const id = DEVICES[section]
    if (!id) return null
    const device = integrations[id] ? current[id] : null
    return device ? stateOf([device.problem]) : NONE
  }
}
