import { useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import { source } from '../../data/source'
import type { Permission } from '../../data/source'
import type { ControlInfo } from '../../data/types'
import { backupStorages } from '../../state/backups'
import { openSettings } from '../../state/route'
import { useTelemetry } from '../../state/telemetry'
import { useRequest } from '../../state/useRequest'
import { Select } from '../Select'
import { Command } from './Command'
import { CodeForm, Step } from './Connection'

interface Account {
  user: string
  token: string
  role: string
  privilege: string
  comment: string
}

/** Creates an account in Proxmox that has a single privilege for the guests. */
const proxmoxCommands = ({ user, token, role, privilege, comment }: Account) => `pveum role add ${role} --privs ${privilege} 2>/dev/null
pveum user add ${user}@pve --comment "${comment}" 2>/dev/null
pveum acl modify /vms --users ${user}@pve --roles ${role}
pveum user token remove ${user}@pve ${token} 2>/dev/null
TOKEN=$(pveum user token add ${user}@pve ${token} --privsep 1 --output-format json)
pveum acl modify /vms --tokens '${user}@pve!${token}' --roles ${role}
echo; echo "$TOKEN" | base64 -w0; echo; echo`

const POWER_COMMANDS = proxmoxCommands({
  user: 'magirack-control',
  token: 'power',
  role: 'MagiRackPower',
  privilege: 'VM.PowerMgmt',
  comment: 'MagiRack, start and stop',
})

const CONSOLE_COMMANDS = proxmoxCommands({
  user: 'magirack-console',
  token: 'console',
  role: 'MagiRackConsole',
  privilege: 'VM.Console',
  comment: 'MagiRack, consoles',
})

/** Makes the account anew each time, so that it never keeps the storage of an earlier choice. */
const backupCommands = (storage: string) => `pveum role add MagiRackBackup --privs "VM.Backup Datastore.AllocateSpace" 2>/dev/null
pveum user delete magirack-backup@pve 2>/dev/null
pveum user add magirack-backup@pve --comment "MagiRack, backups"
pveum acl modify /vms --users magirack-backup@pve --roles MagiRackBackup
pveum acl modify /storage/${storage} --users magirack-backup@pve --roles MagiRackBackup
TOKEN=$(pveum user token add magirack-backup@pve backup --privsep 1 --output-format json)
pveum acl modify /vms --tokens 'magirack-backup@pve!backup' --roles MagiRackBackup
pveum acl modify /storage/${storage} --tokens 'magirack-backup@pve!backup' --roles MagiRackBackup
echo; echo "$TOKEN" | base64 -w0; echo; echo`

interface GuideProps {
  info: ControlInfo
  connection: number
  busy: boolean
  error: string | null
  enable: (code: string) => void
}

function ProxmoxGuide({ commands, explanation, busy, error, enable }: GuideProps & { commands: string; explanation: string }) {
  return (
    <ol className="steps">
      <Step title="Paste these commands in the Proxmox shell">
        <Command>{commands}</Command>
        <p>{explanation}</p>
      </Step>
      <Step title="Paste the code here">
        <CodeForm busy={busy} error={error} onCode={enable} />
      </Step>
    </ol>
  )
}

const PowerGuide = (props: GuideProps) => (
  <ProxmoxGuide
    {...props}
    commands={POWER_COMMANDS}
    explanation="They create a second user that can start, stop and restart your VMs and LXCs, and nothing else. The first one stays read only."
  />
)

const ConsoleGuide = (props: GuideProps) => (
  <ProxmoxGuide
    {...props}
    commands={CONSOLE_COMMANDS}
    explanation="They create a user of its own that can open the consoles of your VMs and LXCs, and nothing else. This needs Proxmox VE 9.1 or newer."
  />
)

function BackupGuide({ connection, busy, error, enable }: GuideProps) {
  const hosts = useTelemetry(({ current }) => current.hosts)
  const storages = useMemo(() => backupStorages(hosts, connection), [hosts, connection])
  const [chosen, setChosen] = useState('')
  const storage = storages.find(({ name }) => name === chosen) ?? storages[0]
  if (!storage) {
    return <p className="note">Proxmox has no storage for backups yet. Add one there under Datacenter, Storage, and come back.</p>
  }
  const { name, backupServer, disks } = storage
  return (
    <ol className="steps">
      <Step title="Paste these commands in the Proxmox shell">
        {storages.length > 1 && (
          <Select label="Save backups to" options={storages.map((entry) => ({ id: entry.name, name: entry.name }))} value={name} onChange={setChosen} />
        )}
        <Command>{backupCommands(name)}</Command>
        <p>They create a user of its own that can back up your VMs and LXCs to {name}. The first one stays read only.</p>
        <p>
          <strong>Good to know:</strong> Proxmox has no permission for just that. In the wrong hands, this key could also read and delete the backups on{' '}
          {name}.{disks && ' Disks can be on it too, so the key could replace a stopped VM or LXC with an old backup.'} Leave this off if you do not need the
          button.
        </p>
        {backupServer && (
          <p>
            Your backup server can prevent the deleting: there, give the user of Proxmox the role <code>DatastoreBackup</code>, and let a prune job
            remove old backups. Then set this storage in Proxmox to keep all backups.
          </p>
        )}
      </Step>
      <Step title="Paste the code here">
        <CodeForm busy={busy} error={error} onCode={enable} />
      </Step>
    </ol>
  )
}

function ProgramGuide({ info, busy, error, enable, device }: GuideProps & { device: string }) {
  return (
    <ol className="steps">
      <Step title={`Paste these commands in the shell of the ${device}, as root`}>
        <Command>{info.commands}</Command>
        <p>
          They install a second small program with an account of its own. It can start, stop and restart your containers and virtual
          machines, and nothing else.
        </p>
      </Step>
      <Step title='Press this when the shell says "Almost done"'>
        <button type="button" className="button primary" disabled={busy} onClick={() => enable('')}>
          {busy ? 'Checking' : 'Check and turn on'}
        </button>
        {error && (
          <p className="problem" role="alert">
            {error}
          </p>
        )}
      </Step>
    </ol>
  )
}

const NasGuide = (props: GuideProps) => <ProgramGuide {...props} device="NAS" />

const DockerGuide = (props: GuideProps) => <ProgramGuide {...props} device="Docker server" />

/** Creates a user that may only work with apps, containers and virtual machines. */
const TRUENAS_COMMANDS = `midclt call user.create '{"username": "magirack-control", "full_name": "MagiRack, start and stop", "group_create": true, "password_disabled": true, "smb": false}' >/dev/null 2>&1
GROUP=$(midclt call group.query '[["group", "=", "magirack-control"]]' '{"get": true}' | python3 -c 'import json, sys; print(json.load(sys.stdin)["gid"])')
ROLES=$(midclt call privilege.roles | python3 -c 'import json, sys; known = [role["name"] for role in json.load(sys.stdin)]; print(json.dumps([name for name in ("APPS_WRITE", "VM_WRITE", "VIRT_INSTANCE_WRITE", "CONTAINER_WRITE") if name in known]))')
midclt call privilege.create '{"name": "MagiRack control", "local_groups": ['$GROUP'], "ds_groups": [], "roles": '"$ROLES"', "web_shell": false}' >/dev/null 2>&1
for ID in $(midclt call api_key.query '[["username", "=", "magirack-control"]]' | python3 -c 'import json, sys; [print(key["id"]) for key in json.load(sys.stdin)]'); do midclt call api_key.delete $ID >/dev/null; done
KEY=$(midclt call api_key.create '{"name": "magirack-control", "username": "magirack-control"}')
echo; echo "$KEY" | base64 -w0; echo; echo`

const TrueNasControlGuide = ({ busy, error, enable }: GuideProps) => (
  <ol className="steps">
    <Step title="Paste these commands in the shell of TrueNAS">
      <Command>{TRUENAS_COMMANDS}</Command>
      <p>
        They create a second user, <code>magirack-control</code>, with a key of its own. The first one stays read only. MagiRack only uses the
        new key to start, stop and restart.
      </p>
      <p>
        <strong>Good to know:</strong> TrueNAS has no permission for just that. In the wrong hands, this key could also change and delete your
        apps, containers and virtual machines, or reach your files through a new app. Leave this off if you do not need the buttons.
      </p>
    </Step>
    <Step title="Paste the code here">
      <CodeForm busy={busy} error={error} onCode={enable} />
    </Step>
  </ol>
)

interface PermissionText {
  title: string
  on: string
  off: string
  needsTwoFactor: string
  guide: (props: GuideProps) => ReactNode
}

const PERMISSIONS: Record<Permission['of'], PermissionText> = {
  guests: {
    title: 'Start, stop and restart',
    on: 'On. You find the buttons when you open one of your VMs and LXCs.',
    off: 'Off. MagiRack can only look at your VMs and LXCs.',
    needsTwoFactor: 'Off. It needs two-factor login first, so that a stolen password is not enough to stop your VMs and LXCs.',
    guide: PowerGuide,
  },
  consoles: {
    title: 'Console',
    on: 'On. You find the console when you open one of your VMs and LXCs.',
    off: 'Off. It shows the terminal of an LXC and the screen of a VM, for example the Windows desktop.',
    needsTwoFactor: 'Off. It needs two-factor login first, so that a stolen password is not enough to get into your VMs and LXCs.',
    guide: ConsoleGuide,
  },
  backups: {
    title: 'Back up now',
    on: 'On. You find the button when you open one of your VMs and LXCs.',
    off: 'Off. It adds a button that backs up one of your VMs and LXCs, for example before an update.',
    needsTwoFactor: 'Off. It needs two-factor login first, so that a stolen password is not enough to fill your storage.',
    guide: BackupGuide,
  },
  nas: {
    title: 'Start, stop and restart',
    on: 'On. You find the buttons when you open one of your containers and virtual machines.',
    off: 'Off. MagiRack can only look at your containers and virtual machines.',
    needsTwoFactor: 'Off. It needs two-factor login first, so that a stolen password is not enough to stop your containers and virtual machines.',
    guide: NasGuide,
  },
  docker: {
    title: 'Start, stop and restart',
    on: 'On. You find the buttons when you open one of your containers.',
    off: 'Off. MagiRack can only look at your containers.',
    needsTwoFactor: 'Off. It needs two-factor login first, so that a stolen password is not enough to stop your containers.',
    guide: DockerGuide,
  },
  truenas: {
    title: 'Start, stop and restart',
    on: 'On. You find the buttons when you open one of your apps, containers and virtual machines.',
    off: 'Off. MagiRack can only look at your apps, containers and virtual machines.',
    needsTwoFactor:
      'Off. It needs two-factor login first, so that a stolen password is not enough to stop your apps, containers and virtual machines.',
    guide: TrueNasControlGuide,
  },
}

/** Lets the owner allow MagiRack to do more than looking at a connected server. */
export function ControlSettings({ permission }: { permission: Permission }) {
  const [version, setVersion] = useState(0)
  const { data: info } = useRequest(`control ${JSON.stringify(permission)} ${version}`, () => source.control(permission))
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  if (!info) return null

  const change = (action: Promise<void>) => {
    setBusy(true)
    setError(null)
    action
      .then(
        () => {
          setOpen(false)
          setVersion((count) => count + 1)
        },
        ({ message }: Error) => setError(message),
      )
      .finally(() => setBusy(false))
  }
  const { title, on, off, needsTwoFactor, guide: Guide } = PERMISSIONS[permission.of]
  const paused = info.enabled ? 'Paused, because two-factor login is off.' : needsTwoFactor
  const state = !info.twoFactor ? paused : info.enabled ? on : off

  return (
    <section className="control-settings">
      <div className="setting">
        <div>
          <h4>{title}</h4>
          <p>
            {state}
            {info.enabled && info.storage && ` Backups go to ${info.storage}.`}
          </p>
        </div>
        {!info.twoFactor && (
          <button type="button" className="button primary" onClick={() => openSettings('account')}>
            Set up two-factor login
          </button>
        )}
        {info.twoFactor && !info.enabled && (
          <button type="button" className="button" aria-expanded={open} onClick={() => setOpen(!open)}>
            {open ? 'Cancel' : 'Turn on'}
          </button>
        )}
        {info.enabled && (
          <button type="button" className="button" disabled={busy} onClick={() => change(source.disableControl(permission))}>
            Turn off
          </button>
        )}
      </div>
      {open && !info.enabled && info.twoFactor && (
        <Guide info={info} connection={permission.connection} busy={busy} error={error} enable={(code) => change(source.enableControl(permission, code))} />
      )}
    </section>
  )
}
