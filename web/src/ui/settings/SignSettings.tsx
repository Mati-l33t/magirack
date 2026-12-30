import { useState } from 'react'
import type { FormEvent } from 'react'
import { source } from '../../data/source'
import type { DeviceId, NasStatus, NeighbourId, RackNumbers } from '../../data/types'
import { needsSecond, SECOND, usePresent } from '../../scene/rackLayout'
import { useApp } from '../../state/app'
import { usualNameOf } from '../../state/nas'
import { dockerDevice, isBox, isServer, nasDevice, numberOf, serverDevice, serverOf } from '../../state/route'
import { LONGEST_SIGN, USUAL_SERVER_SIGN, USUAL_SIGNS } from '../../state/signs'
import { useIsOwner } from '../../state/session'
import { useTelemetry } from '../../state/telemetry'
import { Segments } from '../Segments'

const NAMES: Record<NeighbourId, string> = { switch: 'Network switch', firewall: 'pfSense', ups: 'UPS' }

const RACKS = [
  { id: '1', name: 'Rack 1' },
  { id: '2', name: 'Rack 2' },
]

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

/** Lets the owner write on the signs of the rack, and put devices into a second rack when there are many. */
export function SignSettings() {
  const { signs: shown, setSigns, racks: numbers } = useApp()
  const many = needsSecond(usePresent())
  const rows = useRows()
  const owner = useIsOwner()
  const saved = useTelemetry((state) => state.current.signs)
  const [changes, setChanges] = useState<Partial<Record<DeviceId, string>>>({})
  const [moves, setMoves] = useState<RackNumbers>({})
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState<{ text: string; failed: boolean } | null>(null)

  const rackOf = (id: DeviceId) => moves[id] ?? numbers[id] ?? 1
  const hasPlaces = many || rows.some(({ id }) => rackOf(id) === SECOND)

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
      await source.saveSigns({ ...signs, servers, nas, racks: moves })
      setMessage({ text: 'Saved. The rack shows your changes.', failed: false })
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
      {owner && (shown || hasPlaces) && rows.length > 0 && (
        <form onSubmit={save} data-places={hasPlaces}>
          {hasPlaces && <p>With many devices, some of them can stand in a second rack.</p>}
          {rows.map(({ id, name, saved: text, usual }) => (
            <div key={id} className="sign-row">
              <label htmlFor={`sign-${id}`}>{name}</label>
              <input
                id={`sign-${id}`}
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
              {hasPlaces && (
                <Segments
                  label={`Place of ${name}`}
                  options={RACKS}
                  value={String(rackOf(id))}
                  onChange={(rack) => {
                    setMoves({ ...moves, [id]: Number(rack) })
                    setMessage(null)
                  }}
                />
              )}
            </div>
          ))}
          <div className="sign-save">
            <button type="submit" className="button primary" disabled={busy}>
              {hasPlaces ? 'Save' : 'Save names'}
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
