import { useState } from 'react'
import { source } from '../../data/source'
import type { NasConnection } from '../../data/types'
import { BACKUP_SERVER, OPENMEDIAVAULT, TRUENAS } from '../../state/nas'
import { Segments } from '../Segments'
import type { Choice } from '../Segments'
import { BackupServerGuide } from './BackupServerGuide'
import { Command } from './Command'
import { CodeForm, Step } from './Connection'
import { NasServers } from './NasServers'
import type { GuideProps } from './NasServers'
import { TrueNasGuide } from './TrueNasGuide'
import { useConnect } from './useConnect'

type System = 'openmediavault' | 'linux' | 'truenas' | 'backup'

const SYSTEMS: Choice<System>[] = [
  { id: 'openmediavault', name: OPENMEDIAVAULT },
  { id: 'linux', name: 'Debian or Ubuntu' },
  { id: 'truenas', name: TRUENAS },
  { id: 'backup', name: BACKUP_SERVER },
]

function ProgramGuide({ system, commands, server, onConnected }: GuideProps & { system: System }) {
  const { busy, error, connect } = useConnect((code: string) => source.connectNas('nas', code, server?.id), onConnected)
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

/** The system of the server, or the most common one. */
function usualSystem(server: NasConnection | undefined): System {
  if (server?.trueNAS) return 'truenas'
  if (server?.backup) return 'backup'
  return !server?.system || server.system === OPENMEDIAVAULT ? 'openmediavault' : 'linux'
}

function Guide({ commands, server, onConnected }: GuideProps) {
  const [system, setSystem] = useState(() => usualSystem(server))
  return (
    <>
      <Segments label="What runs on your NAS" options={SYSTEMS} value={system} onChange={setSystem} />
      {system === 'truenas' ? (
        <TrueNasGuide server={server?.id} onConnected={onConnected} />
      ) : system === 'backup' ? (
        <BackupServerGuide server={server?.id} onConnected={onConnected} />
      ) : (
        <ProgramGuide key={system} system={system} commands={commands} server={server} onConnected={onConnected} />
      )}
    </>
  )
}

const LEAD = 'It takes about two minutes. MagiRack only reads and never needs your password.'

export const NasSettings = () => <NasServers kind="nas" lead={LEAD} guide={Guide} />
