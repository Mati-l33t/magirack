import { Step } from './Connection'
import { SnmpSettings } from './SnmpSettings'

export function SwitchSettings() {
  return (
    <SnmpSettings
      device="switch"
      name="the switch"
      lead="It works with managed switches that support SNMP."
      versionLabel="Model"
      leftover="You can also turn SNMP off in the switch afterwards."
      addressHelp="The same address that you open the switch with, without http."
      steps={(community) => (
        <>
          <Step title="Open the SNMP page of the switch">
            <p>
              Sign in to the switch. On a Zyxel GS1900, open Configuration, Management, SNMP. Set <strong>State</strong> to Enable and press
              Apply.
            </p>
            <p>Other switches have the same settings, often under Management or System. Choose SNMP version 2c if it asks.</p>
          </Step>
          <Step title="Add a community string">
            <p>
              Open <strong>Community</strong>, press Add and enter this name. It works like a password. Set <strong>Access Right</strong> to
              Read-Only and press Apply.
            </p>
            {community}
          </Step>
          <Step title="Save it in the switch">
            <p>
              Press <strong>Save</strong> at the top of the page. Without this, the switch forgets the changes when it loses power.
            </p>
          </Step>
        </>
      )}
    />
  )
}
