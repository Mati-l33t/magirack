import { useState } from 'react'
import type { ReactNode } from 'react'
import type { Guest, PowerAction } from '../data/types'
import { backupGuest, backupTarget, useControl } from '../state/control'
import { openSettings } from '../state/route'
import type { SettingsSection } from '../state/route'
import { percent } from './format'

type Risky = Exclude<PowerAction, 'start'>

const CONFIRMATIONS: Record<Risky, { button: string; detail: string }> = {
  reboot: { button: 'Restart', detail: 'It is unavailable until it has started again.' },
  shutdown: { button: 'Shut down', detail: 'It stays off until you start it.' },
  stop: { button: 'Force stop', detail: 'This is like pulling the power cord. Unsaved data can be lost.' },
}

const SELF: Record<Risky, string> = {
  reboot: 'MagiRack itself runs here, so this page is gone for a moment.',
  shutdown: 'MagiRack itself runs here. You can only start it again in Proxmox.',
  stop: 'MagiRack itself runs here. You can only start it again in Proxmox.',
}

interface ConfirmProps {
  question: string
  detail: ReactNode
  button: string
  danger?: boolean
  onConfirm: () => void
  onCancel: () => void
}

/** Takes the place of the buttons until it is answered. */
function Confirm({ question, detail, button, danger = false, onConfirm, onCancel }: ConfirmProps) {
  return (
    <div
      className="power confirm"
      role="alertdialog"
      aria-labelledby="confirm-question"
      aria-describedby="confirm-detail"
      onKeyDown={(event) => {
        if (event.key !== 'Escape') return
        event.preventDefault()
        onCancel()
      }}
    >
      <p>
        <strong id="confirm-question">{question}</strong> <span id="confirm-detail">{detail}</span>
      </p>
      <button type="button" className={danger ? 'button danger' : 'button primary'} onClick={onConfirm}>
        {button}
      </button>
      <button type="button" className="button" autoFocus onClick={onCancel}>
        Cancel
      </button>
    </div>
  )
}

interface PowerControlsProps {
  /** Under which the action is known, see the control state. */
  target: string
  name: string
  running: boolean
  /** Containers have no forced stop, because Docker does that by itself after a moment. */
  container?: boolean
  self?: boolean
  onRun: (action: PowerAction) => void
  /** More buttons in the same row. */
  children?: ReactNode
}

export function PowerControls({ target, name, running, container = false, self = false, onRun, children }: PowerControlsProps) {
  const pending = useControl((state) => state.pending[target])
  const [asking, setAsking] = useState<Risky | null>(null)
  const actions: Risky[] = container ? ['reboot', 'shutdown'] : ['reboot', 'shutdown', 'stop']
  const labelOf = (action: Risky) => (container && action === 'shutdown' ? 'Stop' : CONFIRMATIONS[action].button)
  /** A shutdown can hang, and only a forced stop helps then. */
  const blocked = (action: Risky) => pending !== undefined && !(action === 'stop' && pending !== 'stop')

  if (asking && running && !blocked(asking)) {
    return (
      <Confirm
        question={`${labelOf(asking)} ${name}?`}
        detail={
          <>
            {CONFIRMATIONS[asking].detail} {self && SELF[asking]}
          </>
        }
        button={labelOf(asking)}
        danger
        onConfirm={() => {
          onRun(asking)
          setAsking(null)
        }}
        onCancel={() => setAsking(null)}
      />
    )
  }

  return (
    <div className="power">
      {running || pending === 'reboot' ? (
        actions.map((action) => (
          <button key={action} type="button" className="button" disabled={blocked(action) || !running} onClick={() => setAsking(action)}>
            {labelOf(action)}
          </button>
        ))
      ) : (
        <button type="button" className="button primary" disabled={pending !== undefined} onClick={() => onRun('start')}>
          Start
        </button>
      )}
      {children}
    </div>
  )
}

/** Tells why the last action failed. */
export function PowerProblem({ target }: { target: string }) {
  const error = useControl((state) => state.errors[target])
  const forget = useControl((state) => state.forget)
  if (!error) return null
  return (
    <p className="power-problem" role="alert">
      <span>{error}</span>
      <button type="button" onClick={() => forget(target)}>
        Hide
      </button>
    </p>
  )
}

/** Stands in for the buttons until the owner turns them on. */
export function PowerOff({ section, children }: { section: SettingsSection; children?: ReactNode }) {
  return (
    <div className="power">
      <button type="button" className="quiet" onClick={() => openSettings(section)}>
        Turn on start and stop
      </button>
      {children}
    </div>
  )
}

/** Asks before a backup, because it uses space and keeps the server busy. */
export function BackupQuestion({ guest, storage, onDone }: { guest: Guest; storage: string; onDone: () => void }) {
  return (
    <Confirm
      question={`Back up ${guest.name} now?`}
      detail={`It goes to ${storage}${guest.running ? `, and ${guest.name} keeps running` : ''}. If the limit for backups is reached, Proxmox then deletes the oldest one.`}
      button="Back up now"
      onConfirm={() => {
        void backupGuest(guest)
        onDone()
      }}
      onCancel={onDone}
    />
  )
}

export function BackupButton({ guest, onAsk }: { guest: Guest; onAsk: () => void }) {
  const ordered = useControl((state) => state.pending[backupTarget(guest.key)]) !== undefined
  const { backup } = guest
  const saving = ordered || backup !== undefined
  const label = backup?.progress != null ? `Backing up ${percent(backup.progress)}` : 'Backing up'
  return (
    <button type="button" className="button" disabled={saving} onClick={onAsk}>
      {saving ? label : 'Back up now'}
    </button>
  )
}
