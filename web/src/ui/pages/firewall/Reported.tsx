import type { ReactNode } from 'react'
import type { FirewallDetails } from '../../../data/types'
import { ago } from '../../format'
import { ReportSetup } from '../../settings/ReportSetup'
import { useFirewall } from './useFirewall'

/** Tells that the values of the program are old. */
export function Silence({ details: { silent, time } }: { details: FirewallDetails }) {
  if (!silent) return null
  return (
    <p className="report-silence status" data-status="warning">
      {time > 0 ? `pfSense sent its last report ${ago(time)}.` : 'pfSense has not sent a report yet.'} If it does not start again by itself,
      paste the commands from the settings once more.
    </p>
  )
}

/** Shows a part that needs the program on the firewall, or how to install it. */
export function Reported({ title, children }: { title: string; children: ReactNode }) {
  const { details } = useFirewall()
  return details ? children : <ReportSetup title={title} />
}
