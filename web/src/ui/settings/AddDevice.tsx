import { openSettings } from '../../state/route'
import type { SettingsSection } from '../../state/route'
import { ChevronIcon } from '../icons'
import { useConnectionStates } from './connectionState'
import { SectionIcon } from './SectionIcon'

export interface DeviceChoice {
  id: SettingsSection
  name: string
  detail: string
  /** There can be more than one of them. */
  several?: boolean
}

/** Everything that MagiRack can show and that is not there yet. */
export function AddDevice({ choices }: { choices: DeviceChoice[] }) {
  const stateOf = useConnectionStates()
  const open = choices.filter(({ id, several }) => several || stateOf(id)?.level === 'none')
  return (
    <ul className="device-choices">
      {open.map(({ id, name, detail }) => (
        <li key={id}>
          <button type="button" className="card" onClick={() => openSettings(id)}>
            <span className="settings-icon">
              <SectionIcon section={id} />
            </span>
            <span>
              <strong>{name}</strong>
              <small>{detail}</small>
            </span>
            <ChevronIcon />
          </button>
        </li>
      ))}
    </ul>
  )
}
