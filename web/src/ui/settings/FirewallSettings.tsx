import { source } from '../../data/source'
import { useTelemetry } from '../../state/telemetry'
import { useRequest } from '../../state/useRequest'
import { ago } from '../format'
import { Command } from './Command'
import { Step } from './Connection'
import { ReportSetup } from './ReportSetup'
import { SnmpSettings } from './SnmpSettings'

/** The program on the firewall that sends its logs and more. */
function Reports() {
  const arrived = useTelemetry((state) => state.current.firewall?.details)
  const { data } = useRequest(`report setup state ${Boolean(arrived)}`, () => source.reportSetup(''))
  if (!arrived) return <ReportSetup title="See more of pfSense" />
  return (
    <>
      {arrived.silent || data?.outdated ? (
        <ReportSetup title={arrived.silent ? 'pfSense no longer sends its logs' : 'There is a newer program for pfSense'} />
      ) : (
        <section className="report-setup">
          <h3>Logs and more</h3>
          <p className="status" data-status="ok">
            pfSense sends its logs, connections and names. The last report came {ago(arrived.time)}.
          </p>
        </section>
      )}
      {data && (
        <details className="more">
          <summary>Remove the program from pfSense</summary>
          <p>Paste these commands in pfSense under Diagnostics, Command Prompt, in the box Execute PHP Commands. Then disconnect pfSense here.</p>
          <Command>{data.remove}</Command>
        </details>
      )}
    </>
  )
}

export function FirewallSettings() {
  return (
    <SnmpSettings
      device="firewall"
      name="pfSense"
      lead="pfSense has everything for the first part built in, so nothing is installed. It takes about two minutes."
      versionLabel="pfSense"
      leftover="You can also turn SNMP off in pfSense afterwards."
      addressHelp="The same address that you open pfSense with, without https."
      steps={(community) => (
        <>
          <Step title="Open the SNMP page in pfSense">
            <p>
              Sign in to pfSense and open Services, SNMP. Tick <strong>Enable the SNMP Daemon and its controls</strong>.
            </p>
          </Step>
          <Step title="Set the community string">
            <p>
              Replace the text in <strong>Read Community String</strong> with this one. It works like a password that only allows reading.
            </p>
            {community}
          </Step>
          <Step title="Share it only with your own network">
            <p>
              Leave all <strong>SNMP modules</strong> ticked. Under <strong>Bind Interfaces</strong>, choose LAN instead of All, or the
              network that MagiRack is in. Then press Save.
            </p>
          </Step>
        </>
      )}
    >
      <Reports />
    </SnmpSettings>
  )
}
