import { useState } from 'react'
import { source } from '../../data/source'
import type { Permission } from '../../data/source'
import type { NasInfo } from '../../data/types'
import { OPENMEDIAVAULT, TRUENAS } from '../../state/nas'
import { useTelemetry } from '../../state/telemetry'
import { useRequest } from '../../state/useRequest'
import { Facts } from '../Facts'
import { Segments } from '../Segments'
import type { Choice } from '../Segments'
import { Command } from './Command'
import { CodeForm, ConnectionCard, Step } from './Connection'
import { ControlSettings } from './ControlSettings'
import { NasUpdate } from './NasUpdate'
import { REMOVE_PROGRAM } from './removeProgram'
import { TrueNasGuide } from './TrueNasGuide'
import { useConnect } from './useConnect'

const REFRESH_SECONDS = 3
const PERMISSION: Permission = { of: 'nas' }
const TRUENAS_PERMISSION: Permission = { of: 'truenas' }

type System = 'openmediavault' | 'linux' | 'truenas'

const SYSTEMS: Choice<System>[] = [
  { id: 'openmediavault', name: OPENMEDIAVAULT },
  { id: 'linux', name: 'Debian or Ubuntu' },
  { id: 'truenas', name: TRUENAS },
]

function ProgramGuide({ system, commands, onConnected }: { system: System; commands: string; onConnected: () => void }) {
  const { busy, error, connect } = useConnect(source.connectNas, onConnected)
  return (
    <ol className="steps">
      <Step title="Turn on SSH">
        {system === 'openmediavault' ? (
          <p>
            In OpenMediaVault, open Services, SSH. Switch on <strong>Enabled</strong> and <strong>Public key authentication</strong>, then save
            and apply the changes.
          </p>
        ) : (
          <p>
            Most servers have it already. If yours does not, install it with <code>apt install openssh-server</code>.
          </p>
        )}
      </Step>
      <Step title="Open a shell as root">
        <p>
          Connect with SSH as you usually do, for example <code>ssh root@</code> and the address of your NAS. If you use another account,
          enter <code>sudo -i</code>{system === 'linux' && <> or <code>su -</code></>} first.
        </p>
      </Step>
      <Step title="Paste these commands and press Enter">
        <Command>{commands}</Command>
        <p>
          They install a small program that reports disks, RAID, Docker with the versions of your apps, virtual machines, services and the system log. It takes no orders and changes
          nothing. MagiRack gets a key that can start this program and nothing else, so your password is never needed.
        </p>
        {system === 'linux' && (
          <p>
            The program needs the packages <code>python3</code>, <code>sudo</code> and <code>smartmontools</code>. If one of them is missing,
            the commands install it.
          </p>
        )}
      </Step>
      <Step title="Paste the code here">
        <p>The commands end with a long code. It is not secret.</p>
        <CodeForm busy={busy} error={error} onCode={connect} />
      </Step>
    </ol>
  )
}

/** The system of a server that was connected before, or the most common one. */
function usualSystem({ trueNAS, system }: NasInfo): System {
  if (trueNAS) return 'truenas'
  return system === '' || system === OPENMEDIAVAULT ? 'openmediavault' : 'linux'
}

function Guide({ info, onConnected }: { info: NasInfo; onConnected: () => void }) {
  const [system, setSystem] = useState(() => usualSystem(info))
  return (
    <>
      <Segments label="What runs on your NAS" options={SYSTEMS} value={system} onChange={setSystem} />
      {system === 'truenas' ? (
        <TrueNasGuide onConnected={onConnected} />
      ) : (
        <ProgramGuide key={system} system={system} commands={info.commands} onConnected={onConnected} />
      )}
    </>
  )
}

function Connected({ info, onChange }: { info: NasInfo; onChange: () => void }) {
  const { trueNAS, system, name, version, addresses, user, fingerprint, problem } = info
  const controllable = useTelemetry((state) => state.current.control.nas)
  const outdated = useTelemetry(({ current: { nas } }) => Boolean(nas?.name) && !nas?.problem && Boolean(nas?.outdated))
  return (
    <>
      <ConnectionCard
        name={name}
        problem={problem}
        question={`Disconnect ${name || 'this server'}? To connect it again you need ${trueNAS ? 'a new key' : 'new commands'}.`}
        onDisconnect={() => source.disconnectNas().then(onChange)}
      >
        <Facts
          items={[
            ['Address', addresses[0]],
            [system || 'Version', version],
            ['User', user],
            ['Access', controllable ? 'Read, start and stop' : 'Read only'],
          ]}
        />
        {fingerprint && (
          <div className="fingerprint">
            <span>Certificate</span>
            <code>{fingerprint}</code>
          </div>
        )}
      </ConnectionCard>
      {outdated && <NasUpdate commands={info.commands} />}
      <ControlSettings permission={trueNAS ? TRUENAS_PERMISSION : PERMISSION} />
      <details className="more">
        <summary>Remove MagiRack from the NAS</summary>
        {trueNAS ? (
          <p>
            Disconnect first. Then delete the user <code>{user}</code> in TrueNAS under Credentials, Users. Its key goes with it. If you
            turned on start and stop, also delete the user <code>magirack-control</code>.
          </p>
        ) : (
          <>
            <p>Disconnect first, then run these commands on the NAS as root.</p>
            <Command>{REMOVE_PROGRAM}</Command>
          </>
        )}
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
      {(!info.connected || info.problem) && <Guide info={info} onConnected={reload} />}
    </>
  )
}
