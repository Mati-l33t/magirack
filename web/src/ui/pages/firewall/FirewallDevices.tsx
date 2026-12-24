import { useState } from 'react'
import { source } from '../../../data/source'
import { openPage } from '../../../state/route'
import { useRequest } from '../../../state/useRequest'
import { count } from '../../format'
import { SearchField } from '../../SearchField'
import { useFirewall } from './useFirewall'

const REFRESH_SECONDS = 30

export function FirewallDevices() {
  const { details } = useFirewall()
  const { data, error } = useRequest('seen devices', source.seenDevices, REFRESH_SECONDS)
  const [search, setSearch] = useState('')
  if (!data) return <p className="empty">{error ?? 'Reading the devices'}</p>
  if (data.length === 0) return <p className="empty">pfSense has not seen any devices yet</p>
  const words = search.toLowerCase().split(/\s+/)
  const found = data.filter((device) => {
    const text = [device.name, device.note, device.address, device.network, device.hardware].join(' ').toLowerCase()
    return words.every((word) => text.includes(word))
  })
  return (
    <section>
      <div className="section-title">
        <h3>Devices</h3>
        <p>{count(data.length)} seen by pfSense recently</p>
      </div>
      <SearchField label="Search devices" placeholder="Name, address or network" value={search} onChange={setSearch} />
      {found.length > 0 ? (
        <table className="devices">
          <thead>
            <tr>
              <th scope="col">Address</th>
              <th scope="col">Name</th>
              <th scope="col">Network</th>
              <th scope="col" className="optional">
                Hardware address
              </th>
            </tr>
          </thead>
          <tbody>
            {found.map(({ address, name, page, note, fixed, network, hardware }) => (
              <tr key={`${network} ${address}`}>
                <th scope="row">
                  {address}
                  {fixed && <small>Fixed address</small>}
                </th>
                <td>
                  {page ? (
                    <button type="button" onClick={() => openPage(page)}>
                      {name}
                    </button>
                  ) : (
                    name || '–'
                  )}
                  {note && note !== name && <small>{note}</small>}
                </td>
                <td>{network}</td>
                <td className="optional">{hardware}</td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : (
        <p className="empty">No device matches your search</p>
      )}
      {!details && <p className="note">MagiRack knows the names of your servers, VMs and containers. pfSense does not share the names of other devices this way.</p>}
    </section>
  )
}
