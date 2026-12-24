import { useState } from 'react'
import { source } from '../../data/source'
import type { Permission } from '../../data/source'
import type { NasInfo } from '../../data/types'
import { useTelemetry } from '../../state/telemetry'
import { useRequest } from '../../state/useRequest'
import { Facts } from '../Facts'
import { Command } from './Command'
import { CodeForm, ConnectionCard, Step } from './Connection'
import { ControlSettings } from './ControlSettings'
import { NasUpdate } from './NasUpdate'

const REFRESH_SECONDS = 3
const PERMISSION: Permission = { of: 'nas' }

/** Undoes everything the setup commands did. */
const REMOVE = `userdel magirack; userdel magirack-control
rm -f /usr/local/sbin/magirack-report /usr/local/sbin/magirack-control /etc/sudoers.d/magirack /etc/sudoers.d/magirack-control
rm -rf /var/lib/magirack-report /var/lib/magirack-control`

function Guide({ commands, onConnected }: { commands: string; onConnected: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const connect = (code: string) => {
    setBusy(true)
    setError(null)
    source
      .connectNas(code)
      .then(onConnected, ({ message }: Error) => setError(message))
      .finally(() => setBusy(false))
  }
  return (
    <ol className="steps">
      <Step title="Turn on SSH">
        <p>
          In OpenMediaVault, open Services, SSH. Switch on <strong>Enabled</strong> and <strong>Public key authentication</strong>, then
          save and apply the changes.
        </p>
      </Step>
      <Step title="Open a shell as root">
        <p>
          Connect with SSH as you usually do, for example <code>ssh root@</code> and the address of your NAS. If you use another account,
          enter <code>sudo -i</code> first.
        </p>
      </Step>
      <Step title="Paste these commands and press Enter">
        <Command>{commands}</Command>
        <p>
          They install a small program that reports disks, RAID, Docker with the versions of your apps, virtual machines, services and the system log. It takes no orders and changes
          nothing. MagiRack gets a key that can start this program and nothing else, so your password is never needed.
        </p>
      </Step>
      <Step title="Paste the code here">
        <p>The commands end with a long code. It is not secret.</p>
        <CodeForm busy={busy} error={error} onCode={connect} />
      </Step>
    </ol>
  )
}

function Connected({ info, onChange }: { info: NasInfo; onChange: () => void }) {
  const { name, version, addresses, problem } = info
  const controllable = useTelemetry((state) => state.current.control.nas)
  const outdated = useTelemetry(({ current: { nas } }) => Boolean(nas?.name) && !nas?.problem && Boolean(nas?.outdated))
  return (
    <>
      <ConnectionCard
        name={name}
        problem={problem}
        question={`Disconnect ${name || 'this server'}? To connect it again you need new commands.`}
        onDisconnect={() => source.disconnectNas().then(onChange)}
      >
        <Facts items={[['Address', addresses[0]], ['OpenMediaVault', version], ['Access', controllable ? 'Read, start and stop' : 'Read only']]} />
      </ConnectionCard>
      {outdated && <NasUpdate commands={info.commands} />}
      <ControlSettings permission={PERMISSION} />
      <details className="more">
        <summary>Remove MagiRack from the NAS</summary>
        <p>Disconnect first, then run these commands on the NAS as root.</p>
        <Command>{REMOVE}</Command>
      </details>
    </>
  )
}

export function NasSettings() {
  const [version, setVersion] = useState(0)
  const { data: info, error } = useRequest(`nas ${version}`, source.nas, REFRESH_SECONDS)
  const reload = () => setVersion((count) => count + 1)
  if (!info) return <p className="empty">{error ?? 'Loading'}</p>
  return (
    <>
      {info.connected ? (
        <Connected info={info} onChange={reload} />
      ) : (
        <p className="lead">It takes about two minutes. MagiRack only reads and never needs your password.</p>
      )}
      {(!info.connected || info.problem) && <Guide commands={info.commands} onConnected={reload} />}
    </>
  )
}
