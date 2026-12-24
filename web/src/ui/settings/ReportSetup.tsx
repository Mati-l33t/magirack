import { useState } from 'react'
import { source } from '../../data/source'
import { useRequest } from '../../state/useRequest'
import { Command } from './Command'
import { Step } from './Connection'

/** Lets the owner enter another address when pfSense cannot reach the suggested one. */
function OtherAddress({ address, onAddress }: { address: string; onAddress: (address: string) => void }) {
  return (
    <details className="more">
      <summary>MagiRack has another address for pfSense</summary>
      <p>
        pfSense sends to <code>{address}</code>. Change it only if pfSense cannot reach MagiRack there, and paste the new commands afterwards.
      </p>
      <form
        className="connect-form"
        onSubmit={(event) => {
          event.preventDefault()
          onAddress(String(new FormData(event.currentTarget).get('address')))
        }}
      >
        <label className="field field-wide">
          <span className="visually-hidden">Address of MagiRack</span>
          <input type="text" name="address" className="mono" required autoComplete="off" spellCheck={false} defaultValue={address} />
        </label>
        <button type="submit" className="button">
          Use this address
        </button>
      </form>
    </details>
  )
}

/** Steps to install the program that sends what SNMP cannot tell. */
export function ReportSetup({ title }: { title: string }) {
  const [address, setAddress] = useState('')
  const { data, error } = useRequest(`report setup ${address}`, () => source.reportSetup(address))
  // The steps stay in place while another address is tried.
  const [shown, setShown] = useState(data)
  if (data && data !== shown) setShown(data)
  return (
    <section className="report-setup">
      <h3>{title}</h3>
      <p>
        pfSense can send MagiRack its firewall log, its other logs, the state of your internet and VPN connections, dynamic DNS and the names
        of your devices. For this it needs a small program. You install it once, in about a minute.
      </p>
      {error && <p className="problem">{error}</p>}
      {shown && (
        <ol className="steps">
          <Step title="Open the Command Prompt page in pfSense">
            <p>Sign in to pfSense and open Diagnostics, Command Prompt.</p>
          </Step>
          <Step title="Paste this under Execute PHP Commands">
            <Command>{shown.commands}</Command>
            <p>
              It is the <strong>last box</strong> on the page, not the first one. Then press the <strong>Execute</strong> button below that box. It
              answers with <em>Done</em>.
            </p>
          </Step>
          <Step title="Come back here">
            <p>The values show up by themselves after a few seconds.</p>
          </Step>
        </ol>
      )}
      <p className="note">
        The program only reads. It changes no settings and opens nothing in your firewall. What it sends is encrypted with a key that is part
        of the commands, so keep them to yourself.
      </p>
      {shown && <OtherAddress address={shown.address} onAddress={setAddress} />}
    </section>
  )
}
