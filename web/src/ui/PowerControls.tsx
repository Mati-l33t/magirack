import { useState } from 'react'
import type { PowerAction } from '../data/types'
import { useControl } from '../state/control'
import { openSettings } from '../state/route'
import type { SettingsSection } from '../state/route'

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

interface PowerControlsProps {
  /** Under which the action is known, see the control state. */
  target: string
  name: string
  running: boolean
  /** Containers have no forced stop, because Docker does that by itself after a moment. */
  container?: boolean
  self?: boolean
  onRun: (action: PowerAction) => void
}

export function PowerControls({ target, name, running, container = false, self = false, onRun }: PowerControlsProps) {
  const pending = useControl((state) => state.pending[target])
  const [asking, setAsking] = useState<Risky | null>(null)
  const actions: Risky[] = container ? ['reboot', 'shutdown'] : ['reboot', 'shutdown', 'stop']
  const labelOf = (action: Risky) => (container && action === 'shutdown' ? 'Stop' : CONFIRMATIONS[action].button)
  /** A shutdown can hang, and only a forced stop helps then. */
  const blocked = (action: Risky) => pending !== undefined && !(action === 'stop' && pending !== 'stop')

  if (asking && running && !blocked(asking)) {
    return (
      <div
        className="power confirm"
        role="alertdialog"
        aria-labelledby="confirm-question"
        aria-describedby="confirm-detail"
        onKeyDown={(event) => {
          if (event.key !== 'Escape') return
          event.preventDefault()
          setAsking(null)
        }}
      >
        <p>
          <strong id="confirm-question">
            {labelOf(asking)} {name}?
          </strong>{' '}
          <span id="confirm-detail">
            {CONFIRMATIONS[asking].detail} {self && SELF[asking]}
          </span>
        </p>
        <button
          type="button"
          className="button danger"
          onClick={() => {
            onRun(asking)
            setAsking(null)
          }}
        >
          {labelOf(asking)}
        </button>
        <button type="button" className="button" autoFocus onClick={() => setAsking(null)}>
          Cancel
        </button>
      </div>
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
export function PowerOff({ section }: { section: SettingsSection }) {
  return (
    <div className="power">
      <button type="button" className="quiet" onClick={() => openSettings(section)}>
        Turn on start and stop
      </button>
    </div>
  )
}
