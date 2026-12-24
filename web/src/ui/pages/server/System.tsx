import { source } from '../../../data/source'
import type { SystemInfo } from '../../../data/types'
import { useHost } from '../../../state/hosts'
import { useTelemetry } from '../../../state/telemetry'
import { useRequest } from '../../../state/useRequest'
import { ServiceList } from '../../ServiceList'
import { SpecCard } from '../../SpecCard'
import { bytes, date, duration, percent } from '../../format'
import { Meter } from '../../Meter'

const REFRESH_SECONDS = 30
const DAY = 86_400
/** Proxmox renews its own certificate two weeks before it ends. */
const CERTIFICATE_WARNING = 13 * DAY

const NETWORK_TYPES: Record<string, string> = {
  bond: 'Bond',
  bridge: 'Bridge',
  eth: 'Network card',
  vlan: 'VLAN',
  OVSBond: 'Bond',
  OVSBridge: 'Bridge',
  OVSIntPort: 'Internal port',
}

const CERTIFICATES: Record<string, string> = {
  'pve-root-ca.pem': 'Root of this cluster',
  'pve-ssl.pem': 'Proxmox',
  'pveproxy-ssl.pem': 'Web interface',
}

function Network({ interfaces }: Pick<SystemInfo, 'interfaces'>) {
  return (
    <table className="even">
      <thead>
        <tr>
          <th scope="col">Name</th>
          <th scope="col">Address</th>
          <th scope="col" className="optional">
            Ports
          </th>
          <th scope="col">State</th>
        </tr>
      </thead>
      <tbody>
        {interfaces.map(({ name, type, active, addresses, gateway, ports, comment }) => (
          <tr key={name}>
            <th scope="row">
              {name}
              <small>{[NETWORK_TYPES[type] ?? type, comment].filter(Boolean).join(', ')}</small>
            </th>
            <td>
              {addresses.length > 0 ? addresses.map((address) => <div key={address}>{address}</div>) : '–'}
              {gateway && <small>Gateway {gateway}</small>}
            </td>
            <td className="optional">{ports.join(', ') || '–'}</td>
            <td>
              <span className="status" data-status={active ? 'ok' : 'unknown'}>
                {active ? 'Active' : 'Off'}
              </span>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

function Hardware({ devices }: Pick<SystemInfo, 'devices'>) {
  return (
    <table className="even">
      <thead>
        <tr>
          <th scope="col">Device</th>
          <th scope="col">Maker</th>
          <th scope="col" className="optional">
            Slot
          </th>
          <th scope="col">Kind</th>
        </tr>
      </thead>
      <tbody>
        {devices.map(({ id, kind, name, vendor }) => (
          <tr key={id}>
            <th scope="row">{name}</th>
            <td>{vendor || '–'}</td>
            <td className="optional">{id}</td>
            <td>{kind}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

function Certificates({ certificates, now }: Pick<SystemInfo, 'certificates'> & { now: number }) {
  const status = (expiresAt: number) => {
    const left = expiresAt - now
    return left < 0 ? 'failed' : left < CERTIFICATE_WARNING ? 'warning' : 'ok'
  }
  return (
    <table className="even">
      <thead>
        <tr>
          <th scope="col">Certificate</th>
          <th scope="col">File</th>
          <th scope="col" className="optional" />
          <th scope="col">Valid until</th>
        </tr>
      </thead>
      <tbody>
        {certificates.map(({ file, expiresAt }) => (
          <tr key={file}>
            <th scope="row">{CERTIFICATES[file] ?? 'Other'}</th>
            <td>{file}</td>
            <td className="optional" />
            <td>
              {expiresAt === null ? (
                '–'
              ) : (
                <span className="status" data-status={status(expiresAt)}>
                  {date(expiresAt)}
                </span>
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

const cores = ({ sockets, cores: total, threads }: SystemInfo) =>
  total ? `${sockets > 1 ? `${sockets} × ${total / sockets}` : total} cores, ${threads} threads` : null

export function System() {
  const host = useHost()
  const time = useTelemetry((state) => state.current.time)
  const { data: system, error } = useRequest(`system ${host.id}`, () => source.system(host.id), REFRESH_SECONDS)
  if (!system) return <p className="empty">{error ?? 'Reading the system'}</p>
  const { rootUsed, rootTotal, swapUsed, swapTotal, load, services, interfaces, devices, certificates } = system
  const sections = [
    { title: 'Services', body: services.length > 0 && <ServiceList services={services} /> },
    { title: 'Network', body: interfaces.length > 0 && <Network interfaces={interfaces} /> },
    { title: 'Hardware', body: devices.length > 0 && <Hardware devices={devices} /> },
    { title: 'Certificates', body: certificates.length > 0 && <Certificates certificates={certificates} now={time} /> },
  ]
  return (
    <>
      <div className="halves">
        <SpecCard
          title="Server"
          items={[
            ['Model', host.model],
            ['Processor', host.processor],
            ['Cores', cores(system)],
            ['Load over 1, 5 and 15 min', load.map((value) => value.toFixed(1)).join(', ')],
            ['Uptime', duration(host.uptime)],
          ]}
        >
          {rootTotal > 0 && (
            <Meter label={`System disk, ${bytes(rootUsed)} of ${bytes(rootTotal)}`} value={percent(rootUsed / rootTotal)} ratio={rootUsed / rootTotal} />
          )}
        </SpecCard>
        <SpecCard
          title="Software"
          items={[
            ['Proxmox VE', host.version],
            ['Kernel', system.kernel],
            ['Starts with', system.boot],
            ['Time zone', system.timeZone],
            ['DNS servers', system.nameServers.join(', ')],
          ]}
        >
          {swapTotal > 0 && (
            <Meter label={`Swap, ${bytes(swapUsed)} of ${bytes(swapTotal)}`} value={percent(swapUsed / swapTotal)} ratio={swapUsed / swapTotal} />
          )}
        </SpecCard>
      </div>
      {sections.map(
        ({ title, body }) =>
          body && (
            <section key={title}>
              <div className="section-title">
                <h3>{title}</h3>
              </div>
              {body}
            </section>
          ),
      )}
    </>
  )
}
