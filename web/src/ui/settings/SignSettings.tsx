import { useState } from 'react'
import type { FormEvent } from 'react'
import { source } from '../../data/source'
import type { DeviceId, NeighbourId } from '../../data/types'
import { useApp } from '../../state/app'
import { dockerDevice, dockerOf, isDocker, isServer, serverDevice, serverOf } from '../../state/route'
import { LONGEST_SIGN, USUAL_SERVER_SIGN, usualSignOf } from '../../state/signs'
import { useTelemetry } from '../../state/telemetry'

const NAMES: Record<NeighbourId, string> = { switch: 'Network switch', firewall: 'pfSense', nas: 'NAS', ups: 'UPS' }

interface Row {
  id: DeviceId
  name: string
  saved: string
  usual: string
}

/** The signs from the top of the rack to the bottom. */
function useRows(): Row[] {
  const integrations = useApp((state) => state.integrations)
  const current = useTelemetry((state) => state.current)
  const { hosts, dockers, signs } = current
  const single = hosts.length === 1
  const neighbours = (ids: NeighbourId[]) =>
    ids.filter((id) => integrations[id]).map((id) => ({ id, name: NAMES[id], saved: signs[id], usual: usualSignOf(current, id) }))
  return [
    ...neighbours(['switch', 'firewall']),
    ...hosts.map(({ id, name, sign }) => ({
      id: serverDevice(id),
      name: single ? 'Proxmox' : `Proxmox, ${name}`,
      saved: sign,
      usual: single ? USUAL_SERVER_SIGN : name,
    })),
    ...dockers.map(({ id, name, sign }) => ({
      id: dockerDevice(id),
      name: dockers.length === 1 ? 'Docker' : `Docker, ${name}`,
      saved: sign,
      usual: dockers.length === 1 ? 'Docker' : name,
    })),
    ...neighbours(['nas', 'ups']),
  ]
}

/** Lets the owner write on the signs of the rack. */
export function SignSettings() {
  const { signs: shown, setSigns } = useApp()
  const rows = useRows()
  const saved = useTelemetry((state) => state.current.signs)
  const [changes, setChanges] = useState<Partial<Record<DeviceId, string>>>({})
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState<{ text: string; failed: boolean } | null>(null)

  const save = async (event: FormEvent) => {
    event.preventDefault()
    setBusy(true)
    const servers: Record<string, string> = {}
    const dockers: Record<number, string> = {}
    const signs = { ...saved }
    for (const { id } of rows) {
      const text = changes[id]
      if (text === undefined) continue
      if (isServer(id)) servers[serverOf(id)] = text
      else if (isDocker(id)) dockers[dockerOf(id)] = text
      else signs[id] = text
    }
    try {
      await source.saveSigns({ ...signs, servers, dockers })
      setMessage({ text: 'Saved. The rack shows the new names.', failed: false })
    } catch (problem) {
      setMessage({ text: (problem as Error).message, failed: true })
    }
    setBusy(false)
  }

  return (
    <section className="card sign-settings">
      <label className="toggle">
        <span>
          <strong>Names on the rack</strong>
          <small>Next to each device, at the end of a line.</small>
        </span>
        <input type="checkbox" role="switch" checked={shown} onChange={(event) => setSigns(event.target.checked)} />
      </label>
      {shown && rows.length > 0 && (
        <form onSubmit={save}>
          {rows.map(({ id, name, saved: text, usual }) => (
            <label key={id}>
              <span>{name}</span>
              <input
                type="text"
                className="sign"
                value={changes[id] ?? text}
                maxLength={LONGEST_SIGN}
                placeholder={usual}
                autoComplete="off"
                spellCheck={false}
                onChange={(event) => {
                  setChanges({ ...changes, [id]: event.target.value })
                  setMessage(null)
                }}
              />
            </label>
          ))}
          <div>
            <button type="submit" className="button primary" disabled={busy}>
              Save names
            </button>
            <p className={message?.failed ? 'problem' : undefined} role="status">
              {message?.text ?? 'Leave one empty to use the usual name.'}
            </p>
          </div>
        </form>
      )}
    </section>
  )
}
