import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { create } from 'zustand'
import { ask, get, send } from '../../data/api'
import type { TwoFactorSetup, TwoFactorState } from '../../data/types'
import { useRequest } from '../../state/useRequest'
import { Command } from './Command'
import { Step } from './Connection'

const QUIET_ZONE = 4
/** Fewer codes than this are worth a word. */
const FEW_CODES = 3

/** New recovery codes. They stay until they are saved, even when the settings are closed. */
const useNewCodes = create<{ codes: string[] | null }>(() => ({ codes: null }))
const showCodes = (codes: string[] | null) => useNewCodes.setState({ codes })

const grouped = (secret: string) => secret.match(/.{1,4}/g)?.join(' ') ?? secret

interface CodeFormProps {
  button: string
  recovery?: boolean
  onSubmit: (values: { code: string; password: string }) => Promise<void>
}

/** Asks for a code and the password, which protects against someone at an open browser. */
function CodeForm({ button, recovery = false, onSubmit }: CodeFormProps) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const values = new FormData(event.currentTarget)
    setBusy(true)
    setError(null)
    onSubmit({ code: String(values.get('code')), password: String(values.get('password')) })
      .catch(({ message }: Error) => setError(message))
      .finally(() => setBusy(false))
  }
  return (
    <>
      <form className="connect-form connect-fields" onSubmit={submit}>
        <input type="text" name="username" autoComplete="username" value="admin" readOnly hidden />
        <label className="field">
          <span>{recovery ? 'Code from the app, or a recovery code' : 'Code from the app'}</span>
          <input
            type="text"
            name="code"
            className="mono"
            required
            inputMode={recovery ? 'text' : 'numeric'}
            autoComplete="one-time-code"
            spellCheck={false}
            placeholder="000000"
          />
        </label>
        <label className="field">
          <span>Your MagiRack password</span>
          <input type="password" name="password" required autoComplete="current-password" />
        </label>
        <button type="submit" className="button primary" disabled={busy}>
          {button}
        </button>
      </form>
      {error && (
        <p className="problem" role="alert">
          {error}
        </p>
      )}
    </>
  )
}

function QrCode({ path, size }: TwoFactorSetup) {
  const full = size + 2 * QUIET_ZONE
  return (
    <svg className="qr-code" viewBox={`${-QUIET_ZONE} ${-QUIET_ZONE} ${full} ${full}`} role="img" aria-label="QR code for the authenticator app" shapeRendering="crispEdges">
      <path d={path} />
    </svg>
  )
}

function Setup({ onDone }: { onDone: (recoveryCodes: string[]) => void }) {
  const { data: setup, error } = useRequest('two-factor setup', () => ask<TwoFactorSetup>('POST', 'two-factor/setup'))
  if (!setup) return <p className="empty">{error ?? 'Loading'}</p>
  return (
    <ol className="steps">
      <Step title="Open an authenticator app on your phone">
        <p>Any of them works, for example Aegis, 2FAS, Google Authenticator, or your password manager.</p>
      </Step>
      <Step title="Scan this code">
        <QrCode {...setup} />
        <details className="more">
          <summary>Enter it by hand instead</summary>
          <p>
            Choose a time-based code and enter this key: <code>{grouped(setup.secret)}</code>
          </p>
        </details>
      </Step>
      <Step title="Enter the six digits that the app shows">
        <CodeForm
          button="Turn on"
          onSubmit={async (values) => onDone((await ask<{ recoveryCodes: string[] }>('PUT', 'two-factor', values)).recoveryCodes)}
        />
      </Step>
    </ol>
  )
}

function RecoveryCodes({ codes, onSaved }: { codes: string[]; onSaved: () => void }) {
  const card = useRef<HTMLDivElement>(null)

  // They replace the longer guide, so the page can be scrolled past them.
  useEffect(() => {
    card.current?.scrollIntoView({ block: 'start' })
  }, [])

  return (
    <div ref={card} className="card recovery-codes">
      <h4>Save your recovery codes</h4>
      <p>Each of them signs you in once when you do not have your phone. They are shown only now, so keep them in a safe place.</p>
      <Command>{codes.join('\n')}</Command>
      <button type="button" className="button primary" onClick={onSaved}>
        I have saved them
      </button>
    </div>
  )
}

export function TwoFactorSettings() {
  const [version, setVersion] = useState(0)
  const { data: state } = useRequest(`two-factor ${version}`, () => get<TwoFactorState>('two-factor'))
  const [open, setOpen] = useState(false)
  const codes = useNewCodes((store) => store.codes)
  if (!state) return null

  const reload = () => {
    setOpen(false)
    setVersion((count) => count + 1)
  }
  if (codes) {
    return (
      <RecoveryCodes
        codes={codes}
        onSaved={() => {
          showCodes(null)
          reload()
        }}
      />
    )
  }
  const left = `${state.recoveryCodes} recovery ${state.recoveryCodes === 1 ? 'code' : 'codes'} left.`
  const few = state.recoveryCodes < FEW_CODES ? ' Turn it off and on again for new ones.' : ''
  return (
    <section className="control-settings">
      <div className="setting">
        <div>
          <h4>Two-factor login</h4>
          <p>{state.enabled ? `On. ${left}${few}` : 'Off. With it, signing in also needs a code from your phone.'}</p>
        </div>
        <button type="button" className={state.enabled || open ? 'button' : 'button primary'} aria-expanded={open} onClick={() => setOpen(!open)}>
          {open ? 'Cancel' : state.enabled ? 'Turn off' : 'Set up'}
        </button>
      </div>
      {open && !state.enabled && <Setup onDone={showCodes} />}
      {open && state.enabled && (
        <div className="stack">
          <p>Start, stop and restart are paused while two-factor login is off.</p>
          <CodeForm button="Turn off" recovery onSubmit={(values) => send('DELETE', 'two-factor', values).then(reload)} />
        </div>
      )}
    </section>
  )
}
