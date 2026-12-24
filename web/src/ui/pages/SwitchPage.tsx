import { useState } from 'react'
import type { SwitchPort, SwitchStatus } from '../../data/types'
import { useTelemetry } from '../../state/telemetry'
import { Facts } from '../Facts'
import { count, duration, megabits, moment } from '../format'
import { BoltIcon } from '../icons'
import { deviceOf, linkClass, physicalOrder } from '../ports'
import { Socket } from '../Socket'

const BLOCK_SIZE = 8

const rate = (value: number | null) => (value === null ? '–' : megabits(value))

const LEGEND = [
  { link: 'gigabit', name: '1 Gbit/s or more' },
  { link: 'fast', name: '100 Mbit/s' },
  { link: 'slow', name: '10 Mbit/s' },
  { link: 'none', name: 'No link' },
]

function Overview({ ports, model, uptime, powerUsed, powerTotal }: SwitchStatus) {
  const [selected, setSelected] = useState<number | null>(null)
  const connected = ports.filter((port) => port.speed !== null)
  const showsPower = ports.some((port) => port.powered !== null)
  const fiber = ports.filter((port) => port.kind === 'fiber')
  const copper = ports.filter((port) => port.kind === 'copper').sort(physicalOrder)
  const blocks = Array.from({ length: Math.ceil(copper.length / BLOCK_SIZE) }, (_, index) =>
    copper.slice(index * BLOCK_SIZE, (index + 1) * BLOCK_SIZE),
  )

  const tile = (port: SwitchPort) => (
    <button
      key={port.number}
      type="button"
      className="port"
      data-link={linkClass(port)}
      aria-pressed={port.number === selected}
      aria-label={`Port ${port.number}: ${deviceOf(port)}`}
      data-tip={port.speed === null ? undefined : deviceOf(port)}
      onClick={() => setSelected(port.number === selected ? null : port.number)}
    >
      <Socket kind={port.kind} linked={port.speed !== null} />
      <span>
        {port.number}
        {port.powered && <BoltIcon />}
      </span>
    </button>
  )

  return (
    <>
      <section className="card faceplate">
        <div className="port-map">
          {blocks.map((block) => (
            <div key={block[0].number} className="port-block">
              {block.map(tile)}
            </div>
          ))}
          {fiber.length > 0 && <div className="port-block port-fiber">{fiber.map(tile)}</div>}
        </div>
        <ul className="port-legend">
          {LEGEND.map(({ link, name }) => (
            <li key={link}>
              <i data-link={link} />
              {name}
            </li>
          ))}
          {showsPower && (
            <li>
              <BoltIcon />
              Supplying PoE
            </li>
          )}
        </ul>
      </section>
      <Facts
        items={[
          ['Model', model],
          ['Connected', `${count(connected.length)} of ${count(ports.length)} ports`],
          ['PoE power', powerUsed === null || !powerTotal ? null : `${count(Math.round(powerUsed))} of ${count(powerTotal)} W`],
          ['Uptime', duration(uptime)],
        ]}
      />
      <section>
        <div className="section-title">
          <h3>Connected devices</h3>
        </div>
        <table className="wide-first">
          <thead>
            <tr>
              <th scope="col">Device</th>
              <th scope="col">Port</th>
              <th scope="col" className="spare">
                Speed
              </th>
              {showsPower && (
                <th scope="col" className="optional">
                  PoE
                </th>
              )}
              <th scope="col">Received</th>
              <th scope="col">Sent</th>
            </tr>
          </thead>
          <tbody>
            {connected.map((port) => (
              <tr key={port.number} data-selected={port.number === selected} onClick={() => setSelected(port.number)}>
                <th scope="row">{deviceOf(port)}</th>
                <td>{port.number}</td>
                <td className="spare">{port.speed ? megabits(port.speed) : '–'}</td>
                {showsPower && <td className="optional">{port.powered === null ? '–' : port.powered ? 'On' : 'Off'}</td>}
                <td>{rate(port.received)}</td>
                <td>{rate(port.sent)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </>
  )
}

export function SwitchPage() {
  const network = useTelemetry((state) => state.current.switch)
  if (!network) return null
  const { problem, name } = network
  return (
    <>
      {problem && (
        <p className="page-problem status" data-status="failed" role="status">
          {problem.title}. {name ? `These values are from ${moment(problem.since)}.` : ''}
        </p>
      )}
      {name && (
        <div className="page-body">
          <Overview {...network} />
        </div>
      )}
      {!name && !problem && <p className="page-body empty">Connecting to the switch</p>}
    </>
  )
}
