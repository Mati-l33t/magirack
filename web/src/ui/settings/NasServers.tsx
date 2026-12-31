import { useState } from 'react'
import type { ReactNode } from 'react'
import { isDemo, source } from '../../data/source'
import type { BoxId, NasConnection } from '../../data/types'
import { findNas, kindOf } from '../../state/nas'
import { dockerDevice, nasDevice } from '../../state/route'
import type { ServerSection } from '../../state/servers'
import { useTelemetry } from '../../state/telemetry'
import { useRequest } from '../../state/useRequest'
import { Facts } from '../Facts'
import { Command } from './Command'
import { ConnectionCard } from './Connection'
import { ControlSettings } from './ControlSettings'
import { NasUpdate } from './NasUpdate'

const REFRESH_SECONDS = 3

/** Undoes everything the setup commands did on a server. An account that is still in use cannot be deleted. */
const REMOVE_PROGRAM = `pkill -u magirack; pkill -u magirack-control; sleep 2
userdel magirack; userdel magirack-control
rm -f /usr/local/sbin/magirack-report /usr/local/sbin/magirack-control /etc/sudoers.d/magirack /etc/sudoers.d/magirack-control
rm -rf /var/lib/magirack-report /var/lib/magirack-control`

const WORDS: Record<ServerSection, { another: string; place: string; add: string; one: string }> = {
  'backup-server': { another: 'Another backup server', place: 'Every backup server', add: 'Add a backup server', one: 'backup server' },
  nas: { another: 'Another NAS', place: 'Every NAS', add: 'Add a NAS', one: 'NAS' },
  docker: { another: 'Another server', place: 'Every Docker server', add: 'Add a server', one: 'Docker server' },
}

const sectionOf = ({ kind, backup }: NasConnection): ServerSection => (backup ? 'backup-server' : kind)

export interface GuideProps {
  /** Prepare a server that gets the program of MagiRack. */
  commands: string
  /** Connected server that is connected anew. Without it one is added. */
  server?: NasConnection
  onConnected: () => void
}

type Guide = (props: GuideProps) => ReactNode

const deviceOf = ({ id, kind }: Pick<NasConnection, 'id' | 'kind'>): BoxId => (kind === 'docker' ? dockerDevice(id) : nasDevice(id))

interface ServerProps {
  server: NasConnection
  commands: string
  guide: Guide
  single: boolean
  onChange: () => void
}

function Server({ server, commands, guide: Guide, single, onChange }: ServerProps) {
  const { id, trueNAS, backup, system, name, version, addresses, user, fingerprint, problem } = server
  const device = deviceOf(server)
  const controllable = useTelemetry(({ current }) => Boolean(findNas(current, device)?.control))
  const outdated = useTelemetry(({ current }) => Boolean(findNas(current, device)?.outdated))
  return (
    <section className="server-connection" aria-label={name}>
      <ConnectionCard
        name={name}
        problem={problem}
        question={`Disconnect ${name || 'this server'}? Names and app links stay saved.`}
        onDisconnect={() => source.disconnectNas(id).then(onChange)}
        showsRack={single}
      >
        <Facts
          items={[
            ['Address', addresses[0]],
            [system || 'Version', version],
            [backup ? 'Token' : 'User', user],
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
      {outdated && !problem && <NasUpdate commands={commands} device={kindOf(device)} />}
      {problem && (
        <details className="more">
          <summary>Connect it again</summary>
          <p>Needed when the server has another address, got a new key or was installed again. Names, links and the history stay.</p>
          <Guide commands={commands} server={server} onConnected={onChange} />
        </details>
      )}
      {/* There is nothing to start or stop on a server that keeps backups. */}
      {!backup && <ControlSettings permission={{ of: trueNAS ? 'truenas' : server.kind, connection: id }} />}
    </section>
  )
}

interface AddServerProps {
  section: ServerSection
  commands: string
  guide: Guide
  onConnected: () => void
}

/** Hides the steps for one more server until they are wanted. */
function AddServer({ section, commands, guide: Guide, onConnected }: AddServerProps) {
  const [open, setOpen] = useState(false)
  const { another, place, add } = WORDS[section]
  return (
    <section className="add-server">
      <div className="setting">
        <div>
          <h4>{another}</h4>
          <p>{place} has its own place in the rack.</p>
        </div>
        <button type="button" className="button" aria-expanded={open} onClick={() => setOpen(!open)}>
          {open ? 'Cancel' : add}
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

function Removal({ section, servers }: { section: ServerSection; servers: NasConnection[] }) {
  const trueNAS = servers.find((server) => server.trueNAS)
  const backup = servers.find((server) => server.backup)
  return (
    <details className="more">
      <summary>Remove MagiRack from a {WORDS[section].one}</summary>
      {trueNAS && (
        <p>
          In TrueNAS, disconnect first. Then delete the user <code>{trueNAS.user}</code> under Credentials, Users. Its key goes with it. If you
          turned on start and stop, also delete the user <code>magirack-control</code>.
        </p>
      )}
      {backup && (
        <>
          <p>On Proxmox Backup Server, disconnect first. Then run this command in its shell. The token goes with the user.</p>
          <Command>{`proxmox-backup-manager user remove ${backup.user.split('!')[0]}`}</Command>
        </>
      )}
      {servers.some((server) => !server.trueNAS && !server.backup) && (
        <>
          <p>{trueNAS ? 'On other systems, disconnect' : 'Disconnect'} it first, then run these commands on the server as root.</p>
          <Command>{REMOVE_PROGRAM}</Command>
        </>
      )}
    </details>
  )
}

interface NasServersProps {
  section: ServerSection
  /** Says what to expect while nothing is connected. */
  lead: string
  guide: Guide
}

/** Every connected server of a part of the settings, with a way to add one more. */
export function NasServers({ section, lead, guide: Guide }: NasServersProps) {
  const [version, setVersion] = useState(0)
  const { data: info, error } = useRequest(`nas ${version}`, source.nas, REFRESH_SECONDS)
  const reload = () => setVersion((count) => count + 1)
  if (!info) return <p className="empty">{error ?? 'Loading'}</p>
  const { commands } = info
  const servers = info.servers.filter((server) => sectionOf(server) === section)
  if (servers.length === 0) {
    return (
      <>
        <p className="lead">{lead}</p>
        <Guide commands={commands} onConnected={reload} />
      </>
    )
  }
  return (
    <>
      {servers.map((server) => (
        <Server key={server.id} server={server} commands={commands} guide={Guide} single={servers.length === 1} onChange={reload} />
      ))}
      <AddServer section={section} commands={commands} guide={Guide} onConnected={reload} />
      <Removal section={section} servers={servers} />
    </>
  )
}
