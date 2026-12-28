import type { ReactNode } from 'react'

function Icon({ children }: { children: ReactNode }) {
  return (
    <svg
      width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor"
      strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"
    >
      {children}
    </svg>
  )
}

export const AlertIcon = () => (
  <svg width="22" height="22" viewBox="0 0 24 24" aria-hidden="true">
    <path d="M10.3 3.5 1.7 18.4A2 2 0 0 0 3.4 21.4h17.2a2 2 0 0 0 1.7-3L13.7 3.5a2 2 0 0 0-3.4 0Z" fill="currentColor" />
    <path d="M12 9v5M12 17.4v.1" stroke="var(--alert-mark)" strokeWidth="2.1" strokeLinecap="round" />
  </svg>
)
export const HeatIcon = () => (
  <Icon>
    <path d="M14 14.5V5a2 2 0 0 0-4 0v9.5a4 4 0 1 0 4 0Z" />
    <path d="M12 9v8" />
  </Icon>
)
export const HistoryIcon = () => (
  <Icon>
    <path d="M4.2 9A8.5 8.5 0 1 1 3.5 12.6M4 4.5V9h4.5" />
    <path d="M12 7.5V12l3 2" />
  </Icon>
)
export const BellIcon = ({ crossed = false }: { crossed?: boolean }) => (
  <Icon>
    <path d="M6 16.5V10.5a6 6 0 0 1 12 0v6l1.5 2h-15ZM10 21h4" />
    {crossed && <path d="m3.5 3.5 17 17" />}
  </Icon>
)
export const PlayIcon = () => (
  <svg width="20" height="20" viewBox="0 0 24 24" aria-hidden="true">
    <path d="M8 5.2v13.6a.8.8 0 0 0 1.2.7l11-6.8a.8.8 0 0 0 0-1.4l-11-6.8a.8.8 0 0 0-1.2.7Z" fill="currentColor" />
  </svg>
)
export const PauseIcon = () => (
  <svg width="20" height="20" viewBox="0 0 24 24" aria-hidden="true">
    <path d="M8.5 5.5v13M15.5 5.5v13" stroke="currentColor" strokeWidth="3.4" strokeLinecap="round" />
  </svg>
)
export const SettingsIcon = () => (
  <Icon>
    <path d="M4 7h9M17 7h3M4 17h3M11 17h9" />
    <circle cx="15" cy="7" r="2" />
    <circle cx="9" cy="17" r="2" />
  </Icon>
)
export const OverviewIcon = () => (
  <Icon>
    <rect x="3.5" y="4.5" width="17" height="12" rx="2" />
    <path d="M8.5 20h7M7.5 12.5l3-3 2.5 2 3.5-3.5" />
  </Icon>
)
export const BackIcon = () => (
  <Icon>
    <path d="M19 12H5M11 6l-6 6 6 6" />
  </Icon>
)
export const ExpandIcon = () => (
  <Icon>
    <path d="M14.5 4H20v5.5M20 4l-6.5 6.5M9.5 20H4v-5.5M4 20l6.5-6.5" />
  </Icon>
)
export const ShrinkIcon = () => (
  <Icon>
    <path d="M19 10.5h-5.5V5M13.5 10.5 20 4M5 13.5h5.5V19M10.5 13.5 4 20" />
  </Icon>
)
export const SearchIcon = () => (
  <Icon>
    <circle cx="11" cy="11" r="6.5" />
    <path d="m20 20-4.4-4.4" />
  </Icon>
)
export const ChevronIcon = () => (
  <Icon>
    <path d="m7 10 5 5 5-5" />
  </Icon>
)
export const CheckIcon = () => (
  <Icon>
    <path d="m5 12.5 4.5 4.5L19 7.5" />
  </Icon>
)
export const CloseIcon = () => (
  <Icon>
    <path d="m6 6 12 12M18 6 6 18" />
  </Icon>
)
export const BoltIcon = () => (
  <svg width="9" height="11" viewBox="0 0 9 11" fill="currentColor" aria-hidden="true">
    <path d="M5.4 0 0 6.2h3.3L2.7 11 9 4.4H5.2L5.4 0Z" />
  </svg>
)
export const PlugIcon = () => (
  <Icon>
    <path d="M9 3.5V8M15 3.5V8M6.5 8h11v3.2a5.5 5.5 0 0 1-11 0ZM12 16.7v4" />
  </Icon>
)
export const RackIcon = () => (
  <Icon>
    <path d="M5 3.5h14v17H5ZM5 9.2h14M5 14.8h14M8.2 6.4h.1M8.2 12h.1M8.2 17.6h.1" />
  </Icon>
)
export const Logo = () => (
  <svg width="26" height="26" viewBox="6 6 23 20" aria-hidden="true">
    <rect x="7" y="7" width="18" height="4.5" rx="1.2" fill="var(--accent)" />
    <rect x="10.5" y="13.75" width="18" height="4.5" rx="1.2" fill="currentColor" />
    <rect x="7" y="20.5" width="18" height="4.5" rx="1.2" fill="var(--accent)" />
  </svg>
)
export const PowerIcon = () => (
  <Icon>
    <path d="M12 3.5v8M7.2 6.6a7.5 7.5 0 1 0 9.6 0" />
  </Icon>
)
export const EyeIcon = ({ crossed = false }: { crossed?: boolean }) => (
  <Icon>
    <path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12Z" />
    <circle cx="12" cy="12" r="2.8" />
    {crossed && <path d="M4 20 20 4" />}
  </Icon>
)
export const EditIcon = () => (
  <Icon>
    <path d="M4 20h4L19 9a2.8 2.8 0 0 0-4-4L4 16v4ZM13.5 6.5l4 4" />
  </Icon>
)
export const GlobeIcon = () => (
  <Icon>
    <circle cx="12" cy="12" r="8.5" />
    <path d="M3.5 12h17M12 3.5c5 5 5 12 0 17M12 3.5c-5 5-5 12 0 17" />
  </Icon>
)
export const ExternalIcon = () => (
  <Icon>
    <path d="M13.5 4.5h6v6M19.5 4.5l-8 8M10 5.5H6.5a2 2 0 0 0-2 2v10a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V14" />
  </Icon>
)
export const ContainerIcon = () => (
  <Icon>
    <path d="M12 3.5 20 8v8l-8 4.5L4 16V8zM4 8l8 4.5L20 8M12 12.5v8" />
  </Icon>
)
export const MachineIcon = () => (
  <Icon>
    <rect x="3.5" y="4.5" width="17" height="11.5" rx="1.5" />
    <path d="M9 20h6M12 16v4" />
  </Icon>
)
export const PasteIcon = () => (
  <Icon>
    <path d="M9 5H7a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V7a2 2 0 0 0-2-2h-2" />
    <rect x="9" y="3.5" width="6" height="3.5" rx="1" />
    <path d="M12 10.5v6M9.5 14l2.5 2.5 2.5-2.5" />
  </Icon>
)
export const CameraIcon = () => (
  <Icon>
    <path d="M4 8.5a1.5 1.5 0 0 1 1.5-1.5H8l1.4-2h5.2L16 7h2.5A1.5 1.5 0 0 1 20 8.5v9a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 17.5z" />
    <circle cx="12" cy="12.8" r="3.2" />
  </Icon>
)
export const SmallerTextIcon = () => (
  <Icon>
    <path d="m5 17 4-10 4 10M6.4 13.5h5.2M16 12h4" />
  </Icon>
)
export const LargerTextIcon = () => (
  <Icon>
    <path d="m3.5 18 5-12.5 5 12.5M5.3 13.5h6.4M18 9.5v5M15.5 12h5" />
  </Icon>
)
export const KeyboardIcon = () => (
  <Icon>
    <rect x="3" y="6" width="18" height="12" rx="2" />
    <path d="M7 10h.01M10.3 10h.01M13.7 10h.01M17 10h.01M8.5 14h7" />
  </Icon>
)
export const PlusIcon = () => (
  <Icon>
    <path d="M12 5v14M5 12h14" />
  </Icon>
)
export const UpdateIcon = () => (
  <Icon>
    <path d="M12 19V5.5M6 11.5l6-6 6 6" />
  </Icon>
)
export const UploadIcon = () => (
  <Icon>
    <path d="M12 16V4.5M7 9l5-5 5 5M4.5 15v3a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-3" />
  </Icon>
)
export const CopyIcon = () => (
  <Icon>
    <rect x="8.5" y="8.5" width="11.5" height="11.5" rx="2.5" />
    <path d="M15.5 8.5V6A2 2 0 0 0 13.5 4H6a2 2 0 0 0-2 2v7.5a2 2 0 0 0 2 2h2.5" />
  </Icon>
)
