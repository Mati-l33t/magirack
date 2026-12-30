import { useState } from 'react'
import type { FormEvent } from 'react'
import { get, send } from '../../data/api'
import { useRequest } from '../../state/useRequest'
import { Setting } from './Setting'

/** A second password for people who may look and nothing else. */
export function ViewLoginSettings() {
  const [version, setVersion] = useState(0)
  const { data: state } = useRequest(`view login ${version}`, () => get<{ enabled: boolean }>('view-login'))
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  if (!state) return null

  const run = async (work: () => Promise<void>) => {
    setBusy(true)
    setError(null)
    try {
      await work()
      setOpen(false)
      setVersion((count) => count + 1)
    } catch (problem) {
      setError((problem as Error).message)
    }
    setBusy(false)
  }
  const save = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const values = new FormData(event.currentTarget)
    void run(() => send('PUT', 'view-login', { current: values.get('current'), password: values.get('password') }))
  }

  const purpose = 'A second password for your family or a display on the wall. It cannot change anything, and it shows no logs and no settings.'
  return (
    <section className="control-settings">
      <Setting title="View-only login" detail={state.enabled ? `On. ${purpose}` : purpose}>
        <button
          type="button"
          className="button"
          aria-expanded={open}
          onClick={() => {
            setOpen(!open)
            setError(null)
          }}
        >
          {open ? 'Cancel' : state.enabled ? 'Change' : 'Set up'}
        </button>
      </Setting>
      {open && (
        <div className="stack">
          <p>
            Whoever signs in with it does not need a code from a phone, also when two-factor login is on. They can also open the links that you have added to
            your apps, so there should be no password or key in them.
          </p>
          <form className="connect-form connect-fields" onSubmit={save}>
            <input type="text" name="username" autoComplete="username" value="viewer" readOnly hidden />
            <label className="field">
              <span>Your MagiRack password</span>
              <input type="password" name="current" required autoComplete="off" />
            </label>
            <label className="field">
              <span>View-only password, at least 10 characters</span>
              <input type="password" name="password" required minLength={10} autoComplete="new-password" />
            </label>
            <button type="submit" className="button primary" disabled={busy}>
              {state.enabled ? 'Change the password' : 'Turn on'}
            </button>
            {state.enabled && (
              <button type="button" className="button" disabled={busy} onClick={() => run(() => send('DELETE', 'view-login'))}>
                Turn off
              </button>
            )}
          </form>
          {error && (
            <p className="problem" role="alert">
              {error}
            </p>
          )}
        </div>
      )}
    </section>
  )
}
