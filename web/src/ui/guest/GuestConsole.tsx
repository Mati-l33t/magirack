import { useEffect, useRef, useState } from 'react'
import { isDemo } from '../../data/source'
import type { Guest } from '../../data/types'
import { useHost } from '../../state/hosts'
import { openSettings } from '../../state/route'
import { ExpandIcon, ShrinkIcon } from '../icons'
import { connect } from './console/connect'
import type { ConsoleState } from './console/connect'
import { FindPanel, PastePanel, ScreenTools, TerminalTools, Tool, TouchKeys } from './console/ConsoleTools'
import type { Panel } from './console/ConsoleTools'
import type { ConsoleView } from './console/view'

interface ConsoleProps {
  guest: Guest
  /** Covers the whole page. */
  wide: boolean
  onWide: (wide: boolean) => void
}

const statusOf = (state: ConsoleState) => {
  if (state.phase === 'opening') return 'Opening'
  if (state.phase === 'open') return state.quiet ? 'Press Enter if the console stays empty' : 'Connected'
  return state.error ?? 'The console was closed'
}

function OpenConsole({ guest, wide, onWide }: ConsoleProps) {
  const target = useRef<HTMLDivElement>(null)
  const current = useRef(guest)
  const [attempt, setAttempt] = useState(0)
  const [state, setState] = useState<ConsoleState>({ phase: 'opening' })
  const [connected, setConnected] = useState<ConsoleView | null>(null)
  const [panel, setPanel] = useState<Panel>(null)
  const [copied, setCopied] = useState('')

  useEffect(() => {
    if (!target.current) return
    return connect(current.current, target.current, {
      onState: setState,
      onView: setConnected,
      onFind: () => setPanel('find'),
      onCopied: setCopied,
    })
  }, [attempt])

  const view = state.phase === 'open' ? connected : null
  const closePanel = () => {
    setPanel(null)
    if (view?.kind === 'terminal') view.find('')
    view?.focus()
  }
  const changePanel = (next: Panel) => (next ? setPanel(next) : closePanel())
  const openAgain = () => {
    setConnected(null)
    setPanel(null)
    setCopied('')
    setState({ phase: 'opening' })
    setAttempt(attempt + 1)
  }

  return (
    <div className="console" data-wide={wide}>
      <div className="console-bar">
        <p role="status" data-failed={state.phase === 'closed' && state.error !== undefined}>
          {wide && <strong>{guest.name}</strong>}
          {statusOf(state)}
        </p>
        {state.phase === 'closed' && (
          <button type="button" className="button primary" onClick={openAgain}>
            Open again
          </button>
        )}
        {view?.kind === 'terminal' && <TerminalTools view={view} panel={panel} onPanel={changePanel} />}
        {view?.kind === 'screen' && <ScreenTools view={view} panel={panel} onPanel={changePanel} name={guest.name} copied={copied} />}
        <Tool
          label={wide ? 'Leave full screen' : 'Full screen'}
          onClick={() => {
            onWide(!wide)
            view?.focus()
          }}
        >
          {wide ? <ShrinkIcon /> : <ExpandIcon />}
        </Tool>
      </div>
      {view?.kind === 'terminal' && panel === 'find' && <FindPanel view={view} onClose={closePanel} />}
      {view && panel === 'paste' && <PastePanel view={view} onClose={closePanel} />}
      <div key={attempt} ref={target} className="console-view" />
      {view && <TouchKeys view={view} />}
    </div>
  )
}

let acceptedPlainText = false

/** Console tab of a guest. */
export function GuestConsole(props: ConsoleProps) {
  const { name, running } = props.guest
  const allowed = useHost().control.consoles
  const [accepted, setAccepted] = useState(acceptedPlainText || isDemo || location.protocol === 'https:')

  if (!allowed) {
    return (
      <div className="console-note">
        <h3>The console is off</h3>
        <p>It shows the terminal of an LXC or the screen of a VM, and you can type in it. MagiRack needs a key of its own for that.</p>
        <button type="button" className="button primary" onClick={() => openSettings('proxmox')}>
          Turn on in Settings
        </button>
      </div>
    )
  }
  if (!running) return <p className="empty">Start {name} to open its console.</p>
  if (!accepted) {
    return (
      <div className="console-note">
        <h3>This page is not encrypted</h3>
        <p>
          The address starts with http, so others on your network could read what you type in the console, passwords included. Open MagiRack
          through your reverse proxy with https to avoid that.
        </p>
        <button
          type="button"
          className="button"
          onClick={() => {
            acceptedPlainText = true
            setAccepted(true)
          }}
        >
          Open anyway
        </button>
      </div>
    )
  }
  return <OpenConsole {...props} />
}
