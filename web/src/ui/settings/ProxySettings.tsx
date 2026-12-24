import { useEffect, useState } from 'react'
import { create } from 'zustand'
import { get, send } from '../../data/api'
import { Setting } from './Setting'

interface ProxyInfo {
  /** Trusted here, and not in the configuration file. */
  saved: string[]
  /** Passes on the requests of this browser, but is not trusted yet. */
  unknown?: string
}

const useProxies = create<ProxyInfo>(() => ({ saved: [] }))

const load = async () => useProxies.setState(await get<ProxyInfo>('proxies'), true)

/** Changes something and shows the result, or what went wrong. */
function useChange() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const change = async (method: 'POST' | 'DELETE', path: string) => {
    setBusy(true)
    setError(null)
    try {
      await send(method, path)
      await load()
    } catch (problem) {
      setError((problem as Error).message)
    } finally {
      setBusy(false)
    }
  }
  const problem = error && (
    <p className="problem" role="alert">
      {error}
    </p>
  )
  return { busy, problem, change }
}

/** Shown while a reverse proxy is in front of the page that MagiRack does not know. */
export function ProxyHint() {
  const unknown = useProxies((state) => state.unknown)
  const { busy, problem, change } = useChange()
  useEffect(() => {
    // The hint is not worth an error message.
    load().catch(() => {})
  }, [])
  if (!unknown) return null
  return (
    <section className="card proxy-hint" aria-label="Reverse proxy">
      <h4>Is {unknown} your reverse proxy?</h4>
      <p>
        You reach MagiRack through it. Until MagiRack knows it, all visitors count as one, and the wrong passwords of a stranger pause your own
        sign-in too.
      </p>
      <button type="button" className="button primary" disabled={busy} onClick={() => change('POST', 'proxies')}>
        Yes, trust it
      </button>
      {problem}
    </section>
  )
}

export function KnownProxies() {
  const saved = useProxies((state) => state.saved)
  const { busy, problem, change } = useChange()
  return (
    <>
      {saved.map((address) => (
        <Setting key={address} title={`Reverse proxy ${address}`} detail="MagiRack trusts it to tell the real addresses of visitors.">
          <button type="button" className="button" disabled={busy} onClick={() => change('DELETE', `proxies/${encodeURIComponent(address)}`)}>
            Forget
          </button>
        </Setting>
      ))}
      {problem}
    </>
  )
}
