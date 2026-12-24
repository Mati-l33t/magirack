import type { Tunnel, TunnelPeer } from '../../../data/types'
import { ago, bytes, count, duration } from '../../format'
import { SpecCard } from '../../SpecCard'
import { useFirewall } from './useFirewall'

const withoutPort = (address: string) => address.replace(/^(\d+\.\d+\.\d+\.\d+):\d+$/, '$1').replace(/^\[(.*)\]:\d+$/, '$1')
const connectedFor = (since: number) => (since > 0 ? duration(Date.now() / 1000 - since) : null)

function State({ connected, name }: { connected: boolean; name: string }) {
  return (
    <span className="status" data-status={connected ? 'ok' : 'unknown'}>
      {name}
    </span>
  )
}

/** Others connect to this one. */
function Server({ tunnel: { name, kind, peers } }: { tunnel: Tunnel }) {
  const connected = peers.filter((peer) => peer.connected).length
  return (
    <section>
      <div className="section-title">
        <h3>{name}</h3>
        <p>
          {kind}, {connected === 0 ? 'nobody is connected' : `${count(connected)} connected`}
        </p>
      </div>
      {peers.length > 0 && (
        <table className="wide-first">
          <thead>
            <tr>
              <th scope="col">Who</th>
              <th scope="col" className="optional">
                Address in the VPN
              </th>
              <th scope="col" className="optional">
                Received
              </th>
              <th scope="col" className="optional">
                Sent
              </th>
              <th scope="col">State</th>
            </tr>
          </thead>
          <tbody>
            {peers.map((peer: TunnelPeer) => (
              <tr key={`${peer.name} ${peer.address} ${peer.from}`}>
                <th scope="row">
                  {peer.name}
                  <small>{withoutPort(peer.from) || 'No address yet'}</small>
                </th>
                <td className="optional">{peer.address || '–'}</td>
                <td className="optional">{bytes(peer.received)}</td>
                <td className="optional">{bytes(peer.sent)}</td>
                <td>
                  <State connected={peer.connected} name={peer.connected ? 'Connected' : 'Away'} />
                  <small>{peer.connected ? connectedFor(peer.since) : peer.seen > 0 ? `Seen ${ago(peer.seen)}` : null}</small>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}

/** pfSense connects to somebody else. */
function Client({ tunnel: { name, kind, peers } }: { tunnel: Tunnel }) {
  const peer = peers.find(({ connected }) => connected)
  return (
    <SpecCard
      title={name}
      state={
        <span className="status" data-status={peer ? 'ok' : 'warning'}>
          {peer ? 'Connected' : 'Not connected'}
        </span>
      }
      items={[
        ['Kind', kind],
        ['Server', peer ? withoutPort(peer.from) : null],
        ['Address in the VPN', peer?.address ?? null],
        ['Received', peer ? bytes(peer.received) : null],
        ['Sent', peer ? bytes(peer.sent) : null],
        ['Connected for', peer ? connectedFor(peer.since) : null],
      ]}
    />
  )
}

export function FirewallVpn() {
  const tunnels = useFirewall().details?.tunnels ?? []
  const clients = tunnels.filter(({ serves }) => !serves)
  return (
    <>
      {clients.length > 0 && (
        <div className="halves">
          {clients.map((tunnel, index) => (
            <Client key={`${tunnel.name} ${index}`} tunnel={tunnel} />
          ))}
        </div>
      )}
      {tunnels
        .filter(({ serves }) => serves)
        .map((tunnel, index) => (
          <Server key={`${tunnel.name} ${index}`} tunnel={tunnel} />
        ))}
    </>
  )
}
