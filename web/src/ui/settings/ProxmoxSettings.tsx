import { useState } from 'react'
import { ApiError } from '../../data/api'
import { isDemo, source } from '../../data/source'
import type { ConnectionForm, ConnectionInfo } from '../../data/types'
import { findHost } from '../../state/hosts'
import { useTelemetry } from '../../state/telemetry'
import { useRequest } from '../../state/useRequest'
import { Facts } from '../Facts'
import { Segments } from '../Segments'
import type { Choice } from '../Segments'
import { Command } from './Command'
import { CodeForm, ConnectionCard, Step } from './Connection'
import { ControlSettings } from './ControlSettings'

const REFRESH_SECONDS = 3

/** Prints the address, the certificate and a new read-only token as one code. */
const COMMANDS = `pveum user add magirack@pve --comment "MagiRack, read only" 2>/dev/null
pveum acl modify / --users magirack@pve --roles PVEAuditor
pveum user token remove magirack@pve monitor 2>/dev/null
TOKEN=$(pveum user token add magirack@pve monitor --privsep 1 --output-format json)
pveum acl modify / --tokens 'magirack@pve!monitor' --roles PVEAuditor
CERT=$(openssl s_client -connect localhost:8006 </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256)
echo; echo "$(hostname -i | awk '{print $1}')|$CERT|$TOKEN" | base64 -w0; echo; echo`

interface GuideProps {
  /** Number of the connection that gets a new key. Without it a server is added. */
  connection?: number
  onConnected: () => void
}

/** Sends a connection form and keeps track of its progress. */
function useConnect({ connection, onConnected }: GuideProps) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fingerprint, setFingerprint] = useState<string | null>(null)

  const connect = async (form: ConnectionForm) => {
    setBusy(true)
    setError(null)
    setFingerprint(null)
    try {
      await source.connectServer(form, connection)
      onConnected()
    } catch (problem) {
      const question = problem instanceof ApiError && problem.status === 409 ? problem.fingerprint : undefined
      if (question) setFingerprint(question)
      else setError((problem as Error).message)
    } finally {
      setBusy(false)
    }
  }
  return { busy, error, fingerprint, connect }
}

function WithCommands(props: GuideProps) {
  const { busy, error, connect } = useConnect(props)
  return (
    <ol className="steps">
      <Step title="Open the shell of your Proxmox server">
        <p>In Proxmox, select your server on the left and click Shell. For a cluster, one server is enough: MagiRack finds the others.</p>
      </Step>
      <Step title="Paste these commands and press Enter">
        <Command>{COMMANDS}</Command>
        <p>
          They create the user <code>magirack@pve</code> with the role <code>PVEAuditor</code>, which can look at everything and change
          nothing. At the end they print a long code. Running them again replaces the old token.
        </p>
      </Step>
      <Step title="Paste the code here">
        <CodeForm busy={busy} error={error} onCode={(code) => connect({ code })} />
      </Step>
    </ol>
  )
}

function ByHand(props: GuideProps) {
  const { busy, error, fingerprint, connect } = useConnect(props)
  const [form, setForm] = useState({ address: '', tokenId: 'magirack@pve!monitor', secret: '' })
  const field = (key: keyof typeof form) => ({
    name: key,
    value: form[key],
    onChange: (event: { target: HTMLInputElement }) => setForm({ ...form, [key]: event.target.value }),
  })
  return (
    <ol className="steps">
      <Step title="Create a user">
        <p>
          In Proxmox, open Datacenter, Permissions, Users and click Add. The user name is <code>magirack</code> and the realm is Proxmox
          VE authentication server. MagiRack never uses the password, so choose a long random one.
        </p>
      </Step>
      <Step title="Create an API token">
        <p>
          Open API Tokens and click Add. Select <code>magirack@pve</code>, enter <code>monitor</code> as the token ID and keep Privilege
          Separation on. Copy the secret now, because Proxmox shows it only once.
        </p>
      </Step>
      <Step title="Allow both to read">
        <p>
          Open Permissions and click Add, User Permission. The path is <code>/</code> and the role is <code>PVEAuditor</code>. Then do the
          same with Add, API Token Permission.
        </p>
      </Step>
      <Step title="Enter the details here">
        <form
          className="connect-form connect-fields"
          onSubmit={(event) => {
            event.preventDefault()
            connect({ ...form, fingerprint: '' })
          }}
        >
          <label className="field field-wide">
            <span>Address of the Proxmox server</span>
            <input type="text" required autoComplete="off" spellCheck={false} placeholder="192.0.2.10" {...field('address')} />
          </label>
          <label className="field">
            <span>Token ID</span>
            <input type="text" required autoComplete="off" spellCheck={false} {...field('tokenId')} />
          </label>
          <label className="field">
            <span>Secret</span>
            <input type="password" required autoComplete="off" {...field('secret')} />
          </label>
          {!fingerprint && (
            <button type="submit" className="button primary" disabled={busy}>
              {busy ? 'Connecting' : 'Connect'}
            </button>
          )}
        </form>
        {fingerprint && (
          <div className="card certificate">
            <h4>Is this your server?</h4>
            <p>
              Proxmox signs its own certificate, so please compare it once. In Proxmox, select your server and open System, Certificates.
              The fingerprint there should be:
            </p>
            <code>{fingerprint}</code>
            <button type="button" className="button primary" disabled={busy} onClick={() => connect({ ...form, fingerprint })}>
              It matches, connect
            </button>
          </div>
        )}
        {error && (
          <p className="problem" role="alert">
            {error}
          </p>
        )}
      </Step>
    </ol>
  )
}

type Way = 'commands' | 'hand'

const WAYS: Choice<Way>[] = [
  { id: 'commands', name: 'With commands' },
  { id: 'hand', name: 'By hand' },
]

function Guide(props: GuideProps) {
  const [way, setWay] = useState<Way>('commands')
  return (
    <>
      <Segments label="How to connect" options={WAYS} value={way} onChange={setWay} />
      {way === 'commands' ? <WithCommands {...props} /> : <ByHand {...props} />}
    </>
  )
}

/** Servers of a cluster, each with its own state. */
function Members({ hosts }: Pick<ConnectionInfo, 'hosts'>) {
  return (
    <ul className="members">
      {hosts.map(({ id, name, version, problem }) => (
        <li key={id}>
          <span className="status" data-status={problem ? 'failed' : 'ok'}>
            {name}
          </span>
          <small>{problem ? problem.title : version && `Proxmox VE ${version}`}</small>
        </li>
      ))}
    </ul>
  )
}

function Connection({ info, single, onChange }: { info: ConnectionInfo; single: boolean; onChange: () => void }) {
  const { id, cluster, hosts, problem, url, tokenId, fingerprint } = info
  const control = useTelemetry(({ current }) => findHost(current, hosts[0]?.id)?.control)
  const access = ['Read', control?.guests && 'start and stop', control?.consoles && 'consoles'].filter(Boolean)
  const name = cluster ? `cluster ${cluster}` : (hosts[0]?.name ?? '')
  return (
    <section className="server-connection" aria-label={name}>
      <ConnectionCard
        name={name}
        problem={problem}
        question={`Disconnect ${name || 'this server'}? Names and app links stay saved.`}
        onDisconnect={() => source.disconnectServer(id).then(onChange)}
        showsRack={single}
      >
        {cluster && <Members hosts={hosts} />}
        <Facts
          items={[
            ['Address', url.replace('https://', '')],
            ['Proxmox VE', cluster ? null : (hosts[0]?.version ?? null)],
            ['API token', tokenId],
            ['Access', access.length > 1 ? access.join(', ') : 'Read only'],
          ]}
        />
        {fingerprint && (
          <div className="fingerprint">
            <span>Certificate</span>
            <code>{fingerprint}</code>
          </div>
        )}
      </ConnectionCard>
      {problem && (
        <details className="more">
          <summary>Use a new key</summary>
          <p>Needed when you renewed the certificate or removed the token. Names, links and signs stay.</p>
          <Guide connection={id} onConnected={onChange} />
        </details>
      )}
      <ControlSettings permission={{ of: 'guests', connection: id }} />
      <ControlSettings permission={{ of: 'consoles', connection: id }} />
    </section>
  )
}

/** Hides the steps for one more server until they are wanted. */
function AddServer({ onConnected }: { onConnected: () => void }) {
  const [open, setOpen] = useState(false)
  return (
    <section className="add-server">
      <div className="setting">
        <div>
          <h4>Another server</h4>
          <p>Every server or cluster gets a key of its own.</p>
        </div>
        <button type="button" className="button" aria-expanded={open} onClick={() => setOpen(!open)}>
          {open ? 'Cancel' : 'Add a server'}
        </button>
      </div>
      {open && !isDemo && (
        <Guide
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

export function ProxmoxSettings() {
  const [version, setVersion] = useState(0)
  const { data: connections, error } = useRequest(`proxmox ${version}`, source.connections, REFRESH_SECONDS)
  const reload = () => setVersion((count) => count + 1)
  if (!connections) return <p className="empty">{error ?? 'Loading'}</p>
  if (connections.length === 0) {
    return (
      <>
        <p className="lead">MagiRack gets its own account on your server. It takes about a minute.</p>
        <Guide onConnected={reload} />
      </>
    )
  }
  return (
    <>
      {connections.map((info) => (
        <Connection key={info.id} info={info} single={connections.length === 1} onChange={reload} />
      ))}
      <AddServer onConnected={reload} />
    </>
  )
}
