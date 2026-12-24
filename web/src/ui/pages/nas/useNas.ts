import type { NasStatus } from '../../../data/types'
import { useTelemetry } from '../../../state/telemetry'

/** For parts of the NAS page, which only shows them while there is data. */
export const useNas = () => useTelemetry((state) => state.current.nas) as NasStatus
