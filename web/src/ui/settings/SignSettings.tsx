import { useState } from 'react'
import type { FormEvent } from 'react'
import { source } from '../../data/source'
import type { DeviceId, NasStatus, NeighbourId } from '../../data/types'
import { useApp } from '../../state/app'
import { usualNameOf } from '../../state/nas'
import { dockerDevice, isBox, isServer, nasDevice, numberOf, serverDevice, serverOf } from '../../state/route'
import { LONGEST_SIGN, USUAL_SERVER_SIGN, USUAL_SIGNS } from '../../state/signs'
import { useIsOwner } from '../../state/session'
import { useTelemetry } from '../../state/telemetry'

const NAMES: Record<NeighbourId, string> = { switch: 'Network switch', firewall: 'pfSense', ups: 'UPS' }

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
  const { hosts, nasServers, dockers, signs } = current
  const single = hosts.length === 1
  const neighbours = (ids: NeighbourId[]) =>
    ids.filter((id) => integrations[id]).map((id) => ({ id, name: NAMES[id], saved: signs[id], usual: USUAL_SIGNS[id] }))
  const boxes = (kind: string, deviceOf: typeof nasDevice | typeof dockerDevice, servers: NasStatus[]) =>
    servers.map(({ id, name, sign }) => ({
      id: deviceOf(id),
      name: servers.length === 1 ? kind : `${kind}, ${name}`,
      saved: sign,
      usual: usualNameOf(current, deviceOf(id)),
    }))
  return [
    ...neighbours(['switch', 'firewall']),
    ...hosts.map(({ id, name, sign }) => ({
      id: serverDevice(id),
      name: single ? 'Proxmox' : `Proxmox, ${name}`,
      saved: sign,
      usual: single ? USUAL_SERVER_SIGN : name,
    })),
    ...boxes('Docker', dockerDevice, dockers),
    ...boxes('NAS', nasDevice, nasServers),
    ...neighbours(['ups']),
  ]
}

/** Lets the owner write on the signs of the rack. */
export function SignSettings() {
  const { signs: shown, setSigns } = useApp()
  const rows = useRows()
  const owner = useIsOwner()
  const saved = useTelemetry((state) => state.current.signs)
  const [changes, setChanges] = useState<Partial<Record<DeviceId, string>>>({})
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState<{ text: string; failed: boolean } | null>(null)

  const save = async (event: FormEvent) => {
    event.preventDefault()
    setBusy(true)
    const servers: Record<string, string> = {}
    const nas: Record<number, string> = {}
    const signs = { ...saved }
    for (const { id } of rows) {
      const text = changes[id]
      if (text === undefined) continue
      if (isServer(id)) servers[serverOf(id)] = text
      else if (isBox(id)) nas[numberOf(id)] = text
      else signs[id] = text
    }
    try {
      await source.saveSigns({ ...signs, servers, nas })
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
      {owner && shown && rows.length > 0 && (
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
