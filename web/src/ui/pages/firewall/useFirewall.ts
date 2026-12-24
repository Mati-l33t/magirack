import type { FirewallStatus } from '../../../data/types'
import { useTelemetry } from '../../../state/telemetry'

/** For parts of the firewall page, which only shows them while there is data. */
export const useFirewall = () => useTelemetry((state) => state.current.firewall) as FirewallStatus
