import type { NeighbourId, Problem, Telemetry } from '../../data/types'
import { useApp } from '../../state/app'
import type { IntegrationId } from '../../state/app'
import { openSettings, SETTINGS } from '../../state/route'
import type { SettingsSection } from '../../state/route'
import { serversOf } from '../../state/servers'
import { isOwner } from '../../state/session'
import { useTelemetry } from '../../state/telemetry'

export interface ConnectionState {
  level: 'ok' | 'failed' | 'none'
  text: string
}

const DEVICES: Partial<Record<SettingsSection, NeighbourId>> = { pfsense: 'firewall', switch: 'switch', ups: 'ups' }

const NONE: ConnectionState = { level: 'none', text: 'Not connected' }

const stateOf = (problems: (Problem | null)[]): ConnectionState => {
  const silent = problems.filter(Boolean).length
  if (silent > 0) return { level: 'failed', text: problems.length > 1 ? `${silent} of ${problems.length} do not answer` : 'No answer' }
  return { level: 'ok', text: problems.length > 1 ? `${problems.length} servers` : 'Connected' }
}

/** Null for the parts of the settings that are not about a device. */
function connectionOf(section: SettingsSection, telemetry: Telemetry, lost: Problem | null, integrations: Record<IntegrationId, boolean>) {
  if (section === 'proxmox') {
    if (lost?.setup) return NONE
    // A server that was silent since the start has told nothing about itself.
    if (telemetry.hosts.length === 0) return lost ? stateOf([lost]) : NONE
    return stateOf(telemetry.hosts.map(({ problem }) => problem))
  }
  if (section === 'backup-server' || section === 'nas' || section === 'docker') {
    const servers = serversOf(section, telemetry)
    return servers.length === 0 ? NONE : stateOf(servers.map(({ problem }) => problem))
  }
  if (section === 'websites') {
    const { websites } = telemetry
    const down = websites.filter(({ problem }) => problem).length
    if (websites.length === 0) return NONE
    return down > 0 ? { level: 'failed' as const, text: `${down} of ${websites.length} down` } : { level: 'ok' as const, text: `${websites.length} watched` }
  }
  const id = DEVICES[section]
  if (!id) return null
  const device = integrations[id] ? telemetry[id] : null
  return device ? stateOf([device.problem]) : NONE
}

/** How the connections are doing, by the part of the settings they belong to. */
export function useConnectionStates() {
  const current = useTelemetry((state) => state.current)
  const lost = useTelemetry((state) => state.problem)
  const integrations = useApp((state) => state.integrations)
  return (section: SettingsSection) => connectionOf(section, current, lost, integrations)
}

/** Opens the settings at the first connected device, or where to add one. */
export function openDeviceSettings() {
  if (!isOwner()) return openSettings('appearance')
  const { current, problem } = useTelemetry.getState()
  const { integrations } = useApp.getState()
  const isConnected = (section: SettingsSection) => {
    const connection = connectionOf(section, current, problem, integrations)
    return connection !== null && connection.level !== 'none'
  }
  openSettings(SETTINGS.find(isConnected) ?? 'add')
}
