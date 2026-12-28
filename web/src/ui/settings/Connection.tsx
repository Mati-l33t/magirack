import { useState } from 'react'
import type { ReactNode } from 'react'
import type { Problem } from '../../data/types'
import { closeSettings } from '../../state/route'
import { moment } from '../format'

/** One step of the instructions. */
export function Step({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <li>
      <h4>{title}</h4>
      {children}
    </li>
  )
}

interface AddressFormProps {
  label: string
  /** Suggested address. */
  address: string
  busy: boolean
  error: string | null
  onAddress: (address: string) => void
}

/** Takes the address of a device. */
export function AddressForm({ label, address, busy, error, onAddress }: AddressFormProps) {
  return (
    <>
      <form
        className="connect-form"
        onSubmit={(event) => {
          event.preventDefault()
          onAddress(String(new FormData(event.currentTarget).get('address')))
        }}
      >
        <label className="field field-wide">
          <span className="visually-hidden">{label}</span>
          <input type="text" name="address" className="mono" required autoComplete="off" spellCheck={false} defaultValue={address} placeholder="192.168.1.1" />
        </label>
        <button type="submit" className="button primary" disabled={busy}>
          {busy ? 'Connecting' : 'Connect'}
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

/** Takes the code that the setup commands print. */
export function CodeForm({ busy, error, onCode }: { busy: boolean; error: string | null; onCode: (code: string) => void }) {
  return (
    <>
      <form
        className="connect-form"
        onSubmit={(event) => {
          event.preventDefault()
          onCode(String(new FormData(event.currentTarget).get('code')))
        }}
      >
        <label className="field field-wide">
          <span className="visually-hidden">Connection code</span>
          <input type="text" name="code" className="mono" required autoComplete="off" spellCheck={false} placeholder="Long code from the shell" />
        </label>
        <button type="submit" className="button primary" disabled={busy}>
          {busy ? 'Connecting' : 'Connect'}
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

interface CertificateQuestionProps {
  fingerprint: string
  busy: boolean
  onConfirm: () => void
  /** Where the owner finds the right fingerprint. */
  children: ReactNode
}

/** Asks the owner to compare a certificate that nobody else has signed. */
export function CertificateQuestion({ fingerprint, busy, onConfirm, children }: CertificateQuestionProps) {
  return (
    <div className="card certificate">
      <h4>Is this your server?</h4>
      <p>{children}</p>
      <code>{fingerprint}</code>
      <button type="button" className="button primary" disabled={busy} onClick={onConfirm}>
        It matches, connect
      </button>
    </div>
  )
}

interface ConnectionCardProps {
  /** Empty until the server has answered. */
  name: string
  problem: Problem | null
  /** Asked before disconnecting. */
  question: string
  onDisconnect: () => Promise<void>
  /** Leads back to the rack. One of several cards is enough for that. */
  showsRack?: boolean
  children: ReactNode
}

/** State of a connected device with a way to disconnect it. */
export function ConnectionCard({ name, problem, question, onDisconnect, showsRack = true, children }: ConnectionCardProps) {
  const [asking, setAsking] = useState(false)
  const [error, setError] = useState<string | null>(null)
  return (
    <div className="card connection">
      <p className="status" data-status={problem ? 'failed' : name ? 'ok' : 'unknown'}>
        {problem ? `${name && `${name}: `}${problem.title} since ${moment(problem.since)}` : name ? `Connected to ${name}` : 'Connecting'}
      </p>
      {children}
      {error && <p className="problem">{error}</p>}
      <div className="connection-actions">
        {asking ? (
          <>
            <p>{question}</p>
            <button type="button" className="button danger" onClick={() => onDisconnect().catch(({ message }: Error) => setError(message))}>
              Disconnect
            </button>
            <button type="button" className="button" autoFocus onClick={() => setAsking(false)}>
              Cancel
            </button>
          </>
        ) : (
          <>
            {!problem && showsRack && (
              <button type="button" className="button primary" onClick={closeSettings}>
                Show the rack
              </button>
            )}
            <button type="button" className="button" onClick={() => setAsking(true)}>
              Disconnect
            </button>
          </>
        )}
      </div>
    </div>
  )
}
