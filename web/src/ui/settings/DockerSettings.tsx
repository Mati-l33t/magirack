import { useState } from 'react'
import { isDemo, source } from '../../data/source'
import type { DockerInfo } from '../../data/types'
import { findDocker, mayControl } from '../../state/nas'
import { dockerDevice } from '../../state/route'
import { useTelemetry } from '../../state/telemetry'
import { useRequest } from '../../state/useRequest'
import { Facts } from '../Facts'
import { Command } from './Command'
import { CodeForm, ConnectionCard, Step } from './Connection'
import { ControlSettings } from './ControlSettings'
import { NasUpdate } from './NasUpdate'
import { REMOVE_PROGRAM } from './removeProgram'
import { useConnect } from './useConnect'

const REFRESH_SECONDS = 3

function Guide({ commands, onConnected }: { commands: string; onConnected: () => void }) {
  const { busy, error, connect } = useConnect(source.connectDocker, onConnected)
  return (
    <ol className="steps">
      <Step title="Open a shell as root">
        <p>
          Connect to the server with SSH as you usually do. If you do not use the account <code>root</code>, enter <code>sudo -i</code> or{' '}
          <code>su -</code> first. The server needs Debian or Ubuntu, and its SSH has to stay on.
        </p>
      </Step>
      <Step title="Paste these commands and press Enter">
        <Command>{commands}</Command>
        <p>
          They install a small program that reports your containers with their load and versions, and the state of the server. It takes no
          orders and changes nothing. MagiRack gets a key that can start this program and nothing else, so your password is never needed.
        </p>
        <p>
          The program needs the packages <code>python3</code>, <code>sudo</code> and <code>smartmontools</code>. If one of them is missing,
          the commands install it.
        </p>
      </Step>
      <Step title="Paste the code here">
        <p>The commands end with a long code. It is not secret.</p>
        <CodeForm busy={busy} error={error} onCode={connect} />
      </Step>
    </ol>
  )
}

interface ServerProps {
  info: DockerInfo['servers'][number]
  commands: string
  single: boolean
  onChange: () => void
}

function Server({ info, commands, single, onChange }: ServerProps) {
  const { id, system, name, version, addresses, problem } = info
  const controllable = useTelemetry(({ current }) => mayControl(current, dockerDevice(id)))
  const outdated = useTelemetry(({ current }) => {
    const docker = findDocker(current, dockerDevice(id))
    return Boolean(docker?.outdated) && !docker?.problem
  })
  return (
    <section className="server-connection" aria-label={name}>
      <ConnectionCard
        name={name}
        problem={problem}
        question={`Disconnect ${name || 'this server'}? Names and app links stay saved.`}
        onDisconnect={() => source.disconnectDocker(id).then(onChange)}
        showsRack={single}
      >
        <Facts
          items={[
            ['Address', addresses[0]],
            [system || 'Version', version],
            ['Access', controllable ? 'Read, start and stop' : 'Read only'],
          ]}
        />
      </ConnectionCard>
      {outdated && <NasUpdate commands={commands} device="Docker server" />}
      {problem && (
        <details className="more">
          <summary>Connect it again</summary>
          <p>
            Needed when the server has another address. Names and links stay. A server that was installed again counts as a new one, so disconnect
            this one first.
          </p>
          <Guide commands={commands} onConnected={onChange} />
        </details>
      )}
      <ControlSettings permission={{ of: 'docker', connection: id }} />
    </section>
  )
}

/** Hides the steps for one more server until they are wanted. */
function AddServer({ commands, onConnected }: { commands: string; onConnected: () => void }) {
  const [open, setOpen] = useState(false)
  return (
    <section className="add-server">
      <div className="setting">
        <div>
          <h4>Another server</h4>
          <p>Every Docker server has its own place in the rack.</p>
        </div>
        <button type="button" className="button" aria-expanded={open} onClick={() => setOpen(!open)}>
          {open ? 'Cancel' : 'Add a server'}
        </button>
      </div>
      {open && !isDemo && (
        <Guide
          commands={commands}
          onConnected={() => {
            setOpen(false)
            onConnected()
          }}
        />
      )}
      {open && isDemo && <p>This is the demo. In your own MagiRack, the steps to connect a server are here.</p>}
    </section>
  )
}

export function DockerSettings() {
  const [version, setVersion] = useState(0)
  const { data: info, error } = useRequest(`dockers ${version}`, source.dockers, REFRESH_SECONDS)
  const reload = () => setVersion((count) => count + 1)
  if (!info) return <p className="empty">{error ?? 'Loading'}</p>
  const { commands, servers } = info
  if (servers.length === 0) {
    return (
      <>
        <p className="lead">
          MagiRack reads the containers from Docker itself, so it does not matter whether you use Portainer, Compose or the command line. It
          only reads and never needs your password.
        </p>
        <Guide commands={commands} onConnected={reload} />
      </>
    )
  }
  return (
    <>
      {servers.map((server) => (
        <Server key={server.id} info={server} commands={commands} single={servers.length === 1} onChange={reload} />
      ))}
      <AddServer commands={commands} onConnected={reload} />
      <details className="more">
        <summary>Remove MagiRack from a Docker server</summary>
        <p>Disconnect it first, then run these commands on the server as root.</p>
        <Command>{REMOVE_PROGRAM}</Command>
      </details>
    </>
  )
}
