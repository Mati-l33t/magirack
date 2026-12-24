import { useState } from 'react'
import { source } from '../../data/source'
import { openSettings } from '../../state/route'
import { useTelemetry } from '../../state/telemetry'
import { useRequest } from '../../state/useRequest'
import { Facts } from '../Facts'
import { Command } from './Command'
import { AddressForm, ConnectionCard, Step } from './Connection'

const REFRESH_SECONDS = 3

function Guide({ address, onConnected }: { address: string; onConnected: () => void }) {
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const connect = (entered: string) => {
    setBusy(true)
    setError(null)
    source
      .connectUps(entered, name)
      .then(onConnected, ({ message }: Error) => setError(message))
      .finally(() => setBusy(false))
  }
  return (
    <ol className="steps">
      <Step title="Set up NUT where the USB cable of the UPS ends">
        <p>
          NUT (Network UPS Tools) reads almost every UPS. On Proxmox, Debian or Ubuntu it is the package <strong>nut</strong>, and OpenMediaVault
          has a plugin for it. Many NAS systems have it built in as "network UPS server".
        </p>
      </Step>
      <Step title="Let NUT answer in the network">
        <p>
          A NAS has a switch for this, often with a list of allowed devices. Otherwise add this line to <strong>/etc/nut/upsd.conf</strong>, set{' '}
          <strong>MODE=netserver</strong> in /etc/nut/nut.conf and restart NUT.
        </p>
        <Command>LISTEN 0.0.0.0 3493</Command>
      </Step>
      <Step title="Enter the address of that computer">
        <p>MagiRack only reads. It cannot turn the UPS off, and it needs no password.</p>
        <AddressForm label="Address of the computer with NUT" address={address} busy={busy} error={error} onAddress={connect} />
        <details className="more">
          <summary>There is more than one UPS</summary>
          <p>Enter the name from ups.conf, for example the "rack" in [rack].</p>
          <label className="field field-wide">
            <span>Name of the UPS</span>
            <input type="text" className="mono" autoComplete="off" spellCheck={false} value={name} onChange={({ target }) => setName(target.value)} />
          </label>
        </details>
      </Step>
    </ol>
  )
}

/** Connection to a UPS. The one of pfSense is found without it. */
export function UpsSettings() {
  const [version, setVersion] = useState(0)
  const { data: info, error } = useRequest(`ups ${version}`, source.ups, REFRESH_SECONDS)
  const found = useTelemetry(({ current }) => current.ups?.via === 'pfSense' && current.ups.model)
  const hasFirewall = useTelemetry(({ current }) => current.firewall !== null)
  const reload = () => setVersion((count) => count + 1)
  if (!info) return <p className="empty">{error ?? 'Loading'}</p>
  if (info.connected) {
    return (
      <>
        <ConnectionCard
          name={info.model || info.name}
          problem={info.problem}
          question="Disconnect the UPS? NUT keeps running, and your computers are still shut down by it."
          onDisconnect={() => source.disconnectUps().then(reload)}
        >
          <Facts items={[['Address', info.address], ['Name in NUT', info.name], ['Access', 'Read only']]} />
        </ConnectionCard>
        {info.problem && <Guide address={info.address} onConnected={reload} />}
      </>
    )
  }
  return (
    <>
      {found ? (
        <>
          <div className="card connection">
            <p className="status" data-status="ok">
              Found through pfSense
            </p>
            <Facts items={[['UPS', found], ['Access', 'Read only']]} />
          </div>
          <details className="more">
            <summary>Read another UPS instead</summary>
            <Guide address="" onConnected={reload} />
          </details>
        </>
      ) : (
        <>
          <p className="lead">See power cuts, the charge and how much your devices take.</p>
          {hasFirewall && (
            <div className="card ups-hint">
              <p>
                <strong>Is it plugged into pfSense?</strong> Then install the package nut there, and the program of MagiRack in its newest version. The
                UPS appears here by itself.
              </p>
              <button type="button" className="button" onClick={() => openSettings('pfsense')}>
                Open the pfSense settings
              </button>
            </div>
          )}
          <Guide address="" onConnected={reload} />
        </>
      )}
    </>
  )
}
