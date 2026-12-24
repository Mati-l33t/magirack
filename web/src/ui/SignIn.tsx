import { useEffect, useRef, useState } from 'react'
import type { FormEvent, KeyboardEvent } from 'react'
import { fitsConsole, signInPlace, useConsoleScreen, useWindowFits } from '../state/consoleScreen'
import { prefersReducedMotion } from '../state/motion'
import { useSession } from '../state/session'
import { Brand } from './Brand'
import { CheckIcon, CopyIcon, EyeIcon, PowerIcon } from './icons'
import { ThemeButton } from './ThemeButton'
import { useCopy } from './useCopy'

const MIN_PASSWORD_LENGTH = 10
const RETRY_SECONDS = 3

/** The setup link carries the code, as in "#/setup/ABCD-EFGH-JKLM". */
const codeFromAddress = () => /^#\/setup\/([\w-]+)$/.exec(location.hash)?.[1] ?? ''

function PasswordField({ creating }: { creating: boolean }) {
  const { busy, setTyped } = useSession()
  const [visible, setVisible] = useState(false)
  const [capsLock, setCapsLock] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const watchCapsLock = (event: KeyboardEvent) => setCapsLock(event.getModifierState('CapsLock'))

  return (
    <>
      <label htmlFor="password">
        {creating ? 'New password' : 'Password'}
        {capsLock && <em>Caps Lock is on</em>}
      </label>
      <div className="gate-field">
        <input
          ref={input}
          id="password"
          name="password"
          type={visible ? 'text' : 'password'}
          autoComplete={creating ? 'new-password' : 'current-password'}
          autoFocus={!creating || codeFromAddress() !== ''}
          required
          readOnly={busy}
          spellCheck={false}
          autoCapitalize="off"
          onChange={(event) => setTyped(event.target.value.length)}
          onKeyDown={watchCapsLock}
          onKeyUp={watchCapsLock}
        />
        <button
          type="button"
          className="icon-button"
          aria-label={visible ? 'Hide password' : 'Show password'}
          aria-pressed={visible}
          onClick={() => {
            setVisible(!visible)
            input.current?.focus()
          }}
        >
          <EyeIcon crossed={visible} />
        </button>
      </div>
    </>
  )
}

/** One light per required character. */
function LengthLights() {
  const typed = useSession((state) => state.typed)
  const enough = typed >= MIN_PASSWORD_LENGTH
  return (
    <div className="gate-length" data-enough={enough}>
      <div aria-hidden="true">
        {Array.from({ length: MIN_PASSWORD_LENGTH }, (_, index) => (
          <i key={index} data-lit={index < typed} />
        ))}
      </div>
      <p>{enough ? 'Long enough' : `At least ${MIN_PASSWORD_LENGTH} characters`}</p>
    </div>
  )
}

/** What to run where MagiRack is installed. */
function ServerCommand({ hint, command }: { hint: string; command: string }) {
  const docker = useSession((state) => state.docker)
  const line = docker ? `docker exec magirack ${command}` : command
  const { copied, copy } = useCopy(line)
  return (
    <div className="gate-hint">
      <p>{hint}</p>
      <div className="gate-command">
        <code>{line}</code>
        <button type="button" className="icon-button" aria-label={copied ? 'Copied' : 'Copy the command'} onClick={copy}>
          {copied ? <CheckIcon /> : <CopyIcon />}
        </button>
      </div>
    </div>
  )
}

function CodeField() {
  return (
    <>
      <label htmlFor="code">Setup code</label>
      <div className="gate-field">
        <input
          id="code"
          name="code"
          type="text"
          className="gate-code"
          autoFocus
          required
          autoComplete="off"
          autoCapitalize="characters"
          spellCheck={false}
          placeholder="XXXX-XXXX-XXXX"
        />
      </div>
      <ServerCommand hint="The installer shows it. Or run this on your server:" command="magirack setup-code" />
    </>
  )
}

function SignInForm() {
  const { phase, busy, error, rejections, signIn, setUp } = useSession()
  const form = useRef<HTMLFormElement>(null)
  const creating = phase === 'setup'
  /** The code from the setup link, until it turns out to be wrong. */
  const [linked, setLinked] = useState(codeFromAddress)

  useEffect(() => {
    if (rejections === 0) return
    const wrong = creating && useSession.getState().typed >= MIN_PASSWORD_LENGTH ? '#code' : '#password'
    form.current?.querySelector<HTMLInputElement>(wrong)?.select()
    if (prefersReducedMotion()) return
    const steps = [0, -10, 8, -6, 4, -2, 0]
    form.current?.animate(steps.map((x) => ({ transform: `translateX(${x}px)` })), { duration: 420, easing: 'ease-out' })
  }, [rejections, creating])

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const values = new FormData(event.currentTarget)
    const password = String(values.get('password'))
    if (!creating) return signIn(password)
    await setUp(String(values.get('code')), password)
    const failed = useSession.getState().error !== null
    if (failed && password.length >= MIN_PASSWORD_LENGTH) setLinked('')
    if (!failed && codeFromAddress()) location.replace('#/')
  }

  return (
    <form ref={form} onSubmit={submit} data-busy={busy}>
      {/* Password managers want a user name to save the password under. */}
      <input type="text" name="username" autoComplete="username" value="admin" readOnly hidden />
      {creating && linked && (
        <>
          <p className="gate-welcome">Choose a password for MagiRack. You sign in with it from now on, without a user name.</p>
          <input type="hidden" name="code" value={linked} />
        </>
      )}
      {creating && !linked && <CodeField />}
      <PasswordField creating={creating} />
      {creating && <LengthLights />}
      <button type="submit" className="gate-submit" disabled={busy}>
        <PowerIcon />
        {creating ? 'Save and start' : 'Sign in'}
      </button>
      <p className="gate-message" role="alert">
        {error}
      </p>
      {!creating && rejections > 0 && (
        <ServerCommand hint="Forgot it? Run this on your server, then reload:" command="magirack reset-login" />
      )}
    </form>
  )
}

const CODE_LENGTH = 6

/** Second step with two-factor login. */
function ConfirmForm() {
  const { busy, error, rejections, confirm, setTyped, lock } = useSession()
  const [recovery, setRecovery] = useState(false)
  const form = useRef<HTMLFormElement>(null)
  const [first] = useState(rejections)

  useEffect(() => {
    if (rejections === first) return
    form.current?.querySelector<HTMLInputElement>('#second-code')?.select()
  }, [rejections, first])

  return (
    <form
      ref={form}
      data-busy={busy}
      onSubmit={(event) => {
        event.preventDefault()
        confirm(String(new FormData(event.currentTarget).get('code')))
      }}
    >
      <label htmlFor="second-code">{recovery ? 'Recovery code' : 'Code from your authenticator app'}</label>
      <div className="gate-field">
        <input
          key={String(recovery)}
          id="second-code"
          name="code"
          type="text"
          className="gate-code"
          inputMode={recovery ? 'text' : 'numeric'}
          autoComplete={recovery ? 'off' : 'one-time-code'}
          autoCapitalize="characters"
          autoFocus
          required
          readOnly={busy}
          spellCheck={false}
          placeholder={recovery ? 'XXXX-XXXX-XXXX' : '000000'}
          onChange={({ target }) => {
            setTyped(target.value.length)
            if (!recovery && target.value.replace(/\s/g, '').length === CODE_LENGTH) target.form?.requestSubmit()
          }}
        />
      </div>
      <button type="submit" className="gate-submit" disabled={busy}>
        <PowerIcon />
        Sign in
      </button>
      <p className="gate-message" role="alert">
        {error}
      </p>
      <p className="gate-hint gate-choices">
        <button type="button" onClick={() => setRecovery(!recovery)}>
          {recovery ? 'Use the authenticator app' : 'Use a recovery code'}
        </button>
        <button type="button" onClick={lock}>
          Back
        </button>
      </p>
    </form>
  )
}

function Unreachable() {
  const check = useSession((state) => state.check)
  useEffect(() => {
    const timer = setInterval(check, RETRY_SECONDS * 1000)
    return () => clearInterval(timer)
  }, [check])
  return <p className="gate-offline">MagiRack does not respond. Trying again.</p>
}

/** Puts the form where the screen of the console will be. The scene moves it from there. */
function keepPage(page: HTMLDivElement | null) {
  if (page) {
    const { x, y, scale } = signInPlace(window.innerWidth, window.innerHeight)
    page.style.transform = `translate(${x}px, ${y}px) scale(${scale})`
  }
  useConsoleScreen.setState({ page })
}

/** Stands in front of the rack until the owner signs in, and fades away while the rack starts. It can be typed into while it waits. */
export function SignIn({ waiting }: { waiting: boolean }) {
  const phase = useSession((state) => state.phase)
  const failed = useConsoleScreen((state) => state.failed)
  const onConsole = useWindowFits(fitsConsole) && !failed
  if (phase === 'checking') return null
  return (
    <div
      className="gate"
      data-console={onConsole}
      data-waiting={waiting}
      data-leaving={phase === 'opening'}
    >
      <div className="gate-page" ref={keepPage}>
        <main>
          <h1>
            <Brand />
          </h1>
          {phase === 'unreachable' && <Unreachable />}
          {phase === 'code' && <ConfirmForm />}
          {phase !== 'unreachable' && phase !== 'code' && <SignInForm />}
        </main>
      </div>
      <ThemeButton className="gate-theme" />
    </div>
  )
}
