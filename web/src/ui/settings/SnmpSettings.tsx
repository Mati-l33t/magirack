import { useState } from 'react'
import type { ReactNode } from 'react'
import { source } from '../../data/source'
import type { NetworkDevice } from '../../data/source'
import type { SnmpInfo } from '../../data/types'
import { useRequest } from '../../state/useRequest'
import { Facts } from '../Facts'
import { Command } from './Command'
import { AddressForm, ConnectionCard, Step } from './Connection'

const REFRESH_SECONDS = 3

interface OwnCommunityProps {
  /** Where the string is entered, for example "pfSense". */
  place: string
  value: string
  onChange: (value: string) => void
}

function OwnCommunity({ place, value, onChange }: OwnCommunityProps) {
  return (
    <details className="more">
      <summary>I already use SNMP with my own community string</summary>
      <p>Keep yours in {place} and enter it here, so your other programs still work.</p>
      <label className="field field-wide">
        <span>Your community string</span>
        <input type="text" className="mono" autoComplete="off" spellCheck={false} value={value} onChange={({ target }) => onChange(target.value)} />
      </label>
    </details>
  )
}

export interface SnmpSettingsProps {
  device: NetworkDevice
  /** The device in the middle of a sentence. */
  name: string
  lead: string
  /** What the version field of the connection means. */
  versionLabel: string
  /** Hint after disconnecting. */
  leftover: string
  /** Steps of the guide before the address, with the community string in the middle. */
  steps: (community: ReactNode) => ReactNode
  addressHelp: string
  /** What else can be set up once the device is connected. */
  children?: ReactNode
}

function Guide({ info, device, name, steps, addressHelp, onConnected }: SnmpSettingsProps & { info: SnmpInfo; onConnected: () => void }) {
  const [ownCommunity, setOwnCommunity] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const connect = (address: string) => {
    setBusy(true)
    setError(null)
    source
      .connectSnmp(device, address, ownCommunity)
      .then(onConnected, ({ message }: Error) => setError(message))
      .finally(() => setBusy(false))
  }
  return (
    <ol className="steps">
      {steps(
        <>
          <Command>{info.community}</Command>
          <OwnCommunity place={name} value={ownCommunity} onChange={setOwnCommunity} />
        </>,
      )}
      <Step title={`Enter the address of ${name}`}>
        <p>{addressHelp}</p>
        <AddressForm label={`Address of ${name}`} address={info.address} busy={busy} error={error} onAddress={connect} />
      </Step>
    </ol>
  )
}

/** Connection to a network device that is read over SNMP. */
export function SnmpSettings(props: SnmpSettingsProps) {
  const { device, name, lead, versionLabel, leftover, children } = props
  const [version, setVersion] = useState(0)
  const { data: info, error } = useRequest(`${device} ${version}`, () => source.snmp(device), REFRESH_SECONDS)
  const reload = () => setVersion((count) => count + 1)
  if (!info) return <p className="empty">{error ?? 'Loading'}</p>
  return (
    <>
      {info.connected ? (
        <ConnectionCard
          name={info.name}
          problem={info.problem}
          question={`Disconnect ${info.name || name}? ${leftover}`}
          onDisconnect={() => source.disconnectSnmp(device).then(reload)}
        >
          <Facts items={[['Address', info.address], [versionLabel, info.version], ['Access', 'Read only']]} />
        </ConnectionCard>
      ) : (
        <p className="lead">{lead}</p>
      )}
      {(!info.connected || info.problem) && <Guide {...props} info={info} onConnected={reload} />}
      {info.connected && !info.problem && children}
    </>
  )
}
