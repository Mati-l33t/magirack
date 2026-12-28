import type { ReactNode } from 'react'
import type { DeviceId, NeighbourId } from '../data/types'
import { isDocker, isNas, isServer } from '../state/route'

type Kind = 'rack' | 'server' | 'docker' | 'nas' | NeighbourId

/** Each device as it looks from the front. */
const SHAPES: Record<Kind, ReactNode> = {
  rack: (
    <>
      <rect x="4.5" y="2.8" width="15" height="17" rx="2" />
      <path d="M8 7.2h8M8 11.3h8M8 15.4h8M7 19.8v1.7M17 19.8v1.7" />
    </>
  ),
  server: (
    <>
      <rect x="2.5" y="3.8" width="19" height="7" rx="1.8" />
      <rect x="2.5" y="13.2" width="19" height="7" rx="1.8" />
      <path d="M6.2 7.3h.01M6.2 16.7h.01M13 7.3h5M13 16.7h5" />
    </>
  ),
  docker: (
    <>
      <rect x="2.5" y="13.2" width="19" height="7" rx="1.8" />
      <path d="M6.2 16.7h.01M13 16.7h5M4.4 10.2V6.4h4.2v3.8ZM9.9 10.2V6.4h4.2v3.8ZM15.4 10.2V6.4h4.2v3.8Z" />
    </>
  ),
  nas: (
    <>
      <rect x="3" y="4" width="18" height="16" rx="2" />
      <path d="M7.5 8v5.5M12 8v5.5M16.5 8v5.5M7.5 16.9h.01M11 16.9h5.5" />
    </>
  ),
  firewall: (
    <>
      <path d="M12 2.9 4.6 5.7v5.5c0 4.7 3 8.2 7.4 9.9 4.4-1.7 7.4-5.2 7.4-9.9V5.7Z" />
      <path d="m8.8 11.9 2.3 2.3 4.2-4.4" />
    </>
  ),
  switch: (
    <>
      <rect x="2" y="6.5" width="20" height="11" rx="2" />
      <path d="M5.5 14.2v-2.9h2.6v2.9ZM10.7 14.2v-2.9h2.6v2.9ZM15.9 14.2v-2.9h2.6v2.9Z" />
    </>
  ),
  ups: (
    <>
      <rect x="2.5" y="6" width="16.5" height="12" rx="2.4" />
      <path d="M21.8 10.2v3.6M11.6 8.9 8.4 12.4h4.4l-3.2 3.5" />
    </>
  ),
}

/** Without a device it shows the rack. */
export function DeviceIcon({ device }: { device: DeviceId | null }) {
  const kind = device === null ? 'rack' : isServer(device) ? 'server' : isDocker(device) ? 'docker' : isNas(device) ? 'nas' : device
  return (
    <svg
      className="device-icon"
      width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor"
      strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"
    >
      {SHAPES[kind]}
    </svg>
  )
}
