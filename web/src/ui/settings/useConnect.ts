import { useState } from 'react'
import { ApiError } from '../../data/api'

/** Sends a connection form and keeps track of its progress. */
export function useConnect<Form>(send: (form: Form) => Promise<void>, onConnected: () => void) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  /** Set when the owner has to compare the certificate first. */
  const [fingerprint, setFingerprint] = useState<string | null>(null)

  const connect = async (form: Form) => {
    setBusy(true)
    setError(null)
    setFingerprint(null)
    try {
      await send(form)
      onConnected()
    } catch (problem) {
      const question = problem instanceof ApiError && problem.status === 409 ? problem.fingerprint : undefined
      if (question) setFingerprint(question)
      else setError((problem as Error).message)
    } finally {
      setBusy(false)
    }
  }
  return { busy, error, fingerprint, connect }
}
