import { lazy, Suspense, useEffect, useState } from 'react'
import { isDemo } from '../../data/source'
import type { Guest } from '../../data/types'
import { useApp } from '../../state/app'
import { backupTarget, guestTarget, powerGuest, useControl } from '../../state/control'
import { HostContext, useHost } from '../../state/hosts'
import { useIsOwner } from '../../state/session'
import { useTelemetry } from '../../state/telemetry'
import { PENDING_LABEL } from '../format'
import { AppLinks } from '../AppIcon'
import { CloseIcon, EditIcon } from '../icons'
import { BackupButton, BackupQuestion, PowerControls, PowerOff, PowerProblem } from '../PowerControls'
import { Window } from '../Window'
import { WindowTabs } from '../WindowTabs'
import { GuestEditor } from './GuestEditor'
import { GuestLogs } from './GuestLogs'
import { GuestOverview } from './GuestOverview'

const GuestConsole = lazy(() => import('./GuestConsole').then((module) => ({ default: module.GuestConsole })))

type Tab = 'overview' | 'console' | 'logs'

const TABS: { id: Tab; name: string }[] = [
  { id: 'overview', name: 'Overview' },
  { id: 'console', name: 'Console' },
  { id: 'logs', name: 'Logs' },
]

function GuestWindow({ guest, onClose }: { guest: Guest; onClose: () => void }) {
  const [tab, setTab] = useState<Tab>('overview')
  const [editing, setEditing] = useState(false)
  const [wide, setWide] = useState(false)
  const [askingBackup, setAskingBackup] = useState(false)
  const target = guestTarget(guest.key)
  const pending = useControl((state) => state.pending[target])
  const { control, problem } = useHost()
  const owner = useIsOwner()
  const status = problem ? problem.title : pending ? PENDING_LABEL[pending] : guest.running ? 'Running' : 'Stopped'
  const state = problem ? 'stopped' : pending ? 'pending' : guest.running ? 'running' : 'stopped'

  const backupButton = control.backups && <BackupButton guest={guest} onAsk={() => setAskingBackup(true)} />

  const cancel = () => {
    if (editing) setEditing(false)
    else if (wide) setWide(false)
    else onClose()
  }
  return (
    <Window labelledBy="guest-name" compact={!owner} onClose={onClose} onCancel={cancel} sticky={editing || tab === 'console'}>
      <header>
        <div className="guest-heading">
          <h2 id="guest-name" tabIndex={-1}>{guest.name}</h2>
          <p>
            {guest.kind.toUpperCase()} {guest.id}
            {guest.name !== guest.proxmoxName && `, ${guest.proxmoxName} in Proxmox`}
            <span className="power-state" data-state={state} role="status">
              {status}
            </span>
          </p>
        </div>
        {owner && !editing && (
          <button type="button" className="button edit-button" onClick={() => setEditing(true)}>
            <EditIcon />
            Edit
          </button>
        )}
        <button type="button" className="icon-button" aria-label="Close" onClick={onClose}>
          <CloseIcon />
        </button>
        {!editing && <AppLinks apps={guest.apps} />}
        {!editing && <PowerProblem target={target} />}
        {!editing && <PowerProblem target={backupTarget(guest.key)} />}
      </header>
      {editing ? (
        <GuestEditor guest={guest} onDone={() => setEditing(false)} />
      ) : !owner ? (
        <div className="tab-panel">
          <GuestOverview guest={guest} />
        </div>
      ) : (
        <>
          {askingBackup && control.backups ? (
            <BackupQuestion guest={guest} storage={control.backups} onDone={() => setAskingBackup(false)} />
          ) : control.guests ? (
            <PowerControls target={target} name={guest.name} running={guest.running} self={guest.self} onRun={(action) => powerGuest(guest, action)}>
              {backupButton}
            </PowerControls>
          ) : (
            <PowerOff section="proxmox">{backupButton}</PowerOff>
          )}
          <WindowTabs label={guest.name} tabs={TABS} tab={tab} onTab={setTab}>
            {tab === 'overview' && <GuestOverview guest={guest} />}
            {tab === 'logs' && <GuestLogs guest={guest} />}
            {tab === 'console' && (
              <Suspense fallback={<p className="empty">Opening console</p>}>
                <GuestConsole key={String(guest.running)} guest={guest} wide={wide} onWide={setWide} />
              </Suspense>
            )}
          </WindowTabs>
        </>
      )}
      {isDemo && <footer>Demo data. Actions here do not reach a real server.</footer>}
    </Window>
  )
}

export function GuestDialog() {
  const { guestKey, closeGuest } = useApp()
  // In a cluster the guest can move to another server while it is open.
  const host = useTelemetry(({ current }) => current.hosts.find(({ guests }) => guests.some(({ key }) => key === guestKey)))
  const guest = host?.guests.find(({ key }) => key === guestKey)
  const ready = useTelemetry((state) => state.ready)
  const missing = ready && guestKey !== null && !guest

  useEffect(() => {
    if (missing) closeGuest()
  }, [missing, closeGuest])

  if (!host || !guest) return null
  return (
    <HostContext value={host.id}>
      <GuestWindow key={guest.key} guest={guest} onClose={closeGuest} />
    </HostContext>
  )
}
