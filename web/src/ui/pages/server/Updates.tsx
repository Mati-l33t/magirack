import { source } from '../../../data/source'
import { useHostId } from '../../../state/hosts'
import { useRequest } from '../../../state/useRequest'
import { count } from '../../format'

export function Updates() {
  const host = useHostId()
  const { data, error } = useRequest(`updates ${host}`, () => source.updates(host))
  if (!data) return <p className="empty">{error ?? 'Reading the list of updates'}</p>
  if (data.length === 0) return <p className="empty">Proxmox knows of no updates.</p>
  return (
    <section>
      <div className="section-title">
        <h3>{data.length === 1 ? 'One update' : `${count(data.length)} updates`}</h3>
        <p>Install them from Proxmox</p>
      </div>
      <table>
        <thead>
          <tr>
            <th scope="col">Package</th>
            <th scope="col">Installed</th>
            <th scope="col">Available</th>
          </tr>
        </thead>
        <tbody>
          {data.map(({ package: name, title, installed, available }) => (
            <tr key={name}>
              <th scope="row">
                {name}
                {title && <small>{title}</small>}
              </th>
              <td>{installed || 'New'}</td>
              <td>{available}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  )
}
