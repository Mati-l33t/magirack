import { useState } from 'react'
import type { DynamicName, Gateway } from '../../../data/types'
import { ago, count, milliseconds, percent } from '../../format'
import { GlobeIcon } from '../../icons'

function GatewayCard({ gateway }: { gateway: Gateway }) {
  const { name, network, address, monitor, health, status, delay, loss } = gateway
  return (
    <li className="card gateway" data-health={health}>
      <header>
        <strong>{network || name}</strong>
        <span className="status" data-status={health}>
          {status}
        </span>
      </header>
      <dl>
        <div>
          <dt>Delay</dt>
          <dd>{delay === null ? '–' : milliseconds(delay)}</dd>
        </div>
        <div>
          <dt>Lost packets</dt>
          <dd>{loss === null ? '–' : percent(loss)}</dd>
        </div>
      </dl>
      <small>
        {address}
        {monitor && monitor !== address && `, measured to ${monitor}`}
      </small>
    </li>
  )
}

export function Gateways({ gateways }: { gateways: Gateway[] }) {
  if (gateways.length === 0) return null
  return (
    <section>
      <div className="section-title">
        <h3>Connections</h3>
      </div>
      <ul className="gateways">
        {gateways.map((gateway) => (
          <GatewayCard key={gateway.name} gateway={gateway} />
        ))}
      </ul>
    </section>
  )
}

/** Names shown before the owner asks for all of them. */
const FIRST_NAMES = 4

/** The names that need attention come first, so the rest can stay folded. */
export function DynamicNames({ names }: { names: DynamicName[] }) {
  const [open, setOpen] = useState(false)
  if (names.length === 0) return null
  const fine = names.filter(({ health }) => health === 'ok')
  const sorted = [...names.filter(({ health }) => health !== 'ok'), ...fine]
  const long = names.length > FIRST_NAMES + 1
  const shown = open || !long ? sorted : sorted.slice(0, Math.max(FIRST_NAMES, names.length - fine.length))
  return (
    <section>
      <div className="section-title">
        <h3>Dynamic DNS</h3>
        {long && (
          <p>
            {count(fine.length)} of {count(names.length)} up to date
          </p>
        )}
      </div>
      <ul className="dynamic-names">
        {shown.map(({ host, provider, address, current, updated, health, status }) => (
          <li key={`${host} ${provider}`} className="card" data-health={health}>
            <GlobeIcon />
            <div>
              <strong>{host}</strong>
              <small>
                {address ? `Points to ${address}` : 'Has no address yet'}
                {health === 'warning' && current && address && `, but yours is ${current}`}
              </small>
            </div>
            <div>
              <span className="status" data-status={health}>
                {status}
              </span>
              <small>{updated > 0 ? `${provider}, ${ago(updated)}` : provider}</small>
            </div>
          </li>
        ))}
      </ul>
      {long && (
        <button type="button" className="button packets-more" aria-expanded={open} onClick={() => setOpen(!open)}>
          {open ? 'Show fewer names' : `Show all ${count(names.length)} names`}
        </button>
      )}
    </section>
  )
}
