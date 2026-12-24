interface Service {
  name: string
  description?: string
  state: 'running' | 'failed' | 'off'
}

const STATES = {
  running: { name: 'Running', status: 'ok' },
  failed: { name: 'Failed', status: 'failed' },
  off: { name: 'Off', status: 'unknown' },
}

export function ServiceList({ services }: { services: Service[] }) {
  return (
    <ul className="services">
      {services.map(({ name, description, state }) => (
        <li key={name} data-tip={description && description !== name ? description : undefined}>
          <strong>{name}</strong>
          <span className="status" data-status={STATES[state].status}>
            {STATES[state].name}
          </span>
        </li>
      ))}
    </ul>
  )
}
