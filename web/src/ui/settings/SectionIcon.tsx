import type { ReactNode } from 'react'
import type { SettingsSection } from '../../state/route'
import { DeviceIcon } from '../DeviceIcon'

const SHAPES: Partial<Record<SettingsSection, ReactNode>> = {
  'backup-server': (
    <>
      <rect x="3" y="4" width="18" height="5.4" rx="1.8" />
      <path d="M4.8 9.4v8.1a2.5 2.5 0 0 0 2.5 2.5h9.4a2.5 2.5 0 0 0 2.5-2.5V9.4M9.6 13.4h4.8" />
    </>
  ),
  websites: (
    <>
      <circle cx="12" cy="12" r="8.8" />
      <path d="M3.2 12h17.6M12 3.2c5.2 5.2 5.2 12.4 0 17.6M12 3.2c-5.2 5.2-5.2 12.4 0 17.6" />
    </>
  ),
  add: <path d="M12 5.5v13M5.5 12h13" />,
  alerts: <path d="M6 16.5V10.5a6 6 0 0 1 12 0v6l1.5 2h-15ZM10 21h4" />,
  appearance: (
    <>
      <circle cx="12" cy="12" r="8.5" />
      <path d="M12 3.5a8.5 8.5 0 0 1 0 17Z" fill="currentColor" />
    </>
  ),
  install: (
    <>
      <rect x="6" y="2.5" width="12" height="19" rx="2.6" />
      <path d="M12 7v6.5M9.3 11l2.7 2.7 2.7-2.7M10.5 18h3" />
    </>
  ),
  account: (
    <>
      <rect x="4.5" y="10.5" width="15" height="10" rx="2.4" />
      <path d="M8 10.5V7.6a4 4 0 0 1 8 0v2.9M12 14.6v2" />
    </>
  ),
  about: (
    <>
      <circle cx="12" cy="12" r="8.8" />
      <path d="M12 11.2v5M12 7.8h.01" />
    </>
  ),
}

/** Icon of a part of the settings. Connections use the one of their device. */
export function SectionIcon({ section }: { section: SettingsSection }) {
  if (section === 'proxmox') return <DeviceIcon device="server/" />
  if (section === 'docker') return <DeviceIcon device="docker/0" />
  if (section === 'pfsense') return <DeviceIcon device="firewall" />
  if (section === 'nas' || section === 'switch' || section === 'ups') return <DeviceIcon device={section} />
  return (
    <svg
      className="device-icon"
      width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor"
      strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"
    >
      {SHAPES[section]}
    </svg>
  )
}
