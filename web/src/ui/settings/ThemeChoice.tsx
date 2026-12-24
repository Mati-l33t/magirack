import { useId } from 'react'
import { useApp } from '../../state/app'
import type { Theme } from '../../state/app'
import { changeTheme } from '../../state/themeChange'

interface Room {
  wall: [string, string]
  floor: string
  light: string
  rack: string
  bay: string
  screen: string
  panel: string
  ink: string
}

const ROOMS: Record<Theme, Room> = {
  dark: {
    wall: ['#34363b', '#0c0c0e'],
    floor: '#1b1b1e',
    light: 'rgb(255 255 255 / 0.07)',
    rack: '#101013',
    bay: '#2b2c31',
    screen: '#050506',
    panel: 'rgb(48 48 54 / 0.85)',
    ink: 'rgb(255 255 255 / 0.62)',
  },
  light: {
    wall: ['#f1ece3', '#d5d1c9'],
    floor: '#b9b7b2',
    light: 'rgb(255 255 255 / 0.55)',
    rack: '#fbfaf8',
    bay: '#3a3b3f',
    screen: '#fffdf9',
    panel: 'rgb(255 255 255 / 0.88)',
    ink: 'rgb(20 18 14 / 0.55)',
  },
}

const NAMES: Record<Theme, string> = { dark: 'Dark', light: 'Light' }

/** The app in small, as it looks with a theme. */
function Preview({ theme }: { theme: Theme }) {
  const id = useId()
  const { wall, floor, light, rack, bay, screen, panel, ink } = ROOMS[theme]
  return (
    <svg viewBox="0 0 240 138" aria-hidden="true">
      <linearGradient id={id} x1="0" y1="0" x2="1" y2="1">
        <stop stopColor={wall[0]} />
        <stop offset="1" stopColor={wall[1]} />
      </linearGradient>
      <rect width="240" height="138" fill={`url(#${id})`} />
      <path d="M0 98 240 92v46H0Z" fill={floor} />
      <path d={theme === 'dark' ? 'M60 0h46l84 138H96Z' : 'M78 8h34v32H78ZM118 8h34v32h-34ZM78 46h34v32H78ZM118 46h34v32h-34Z'} fill={light} transform={theme === 'dark' ? undefined : 'skewY(6)'} />
      <ellipse cx="186" cy="125" rx="42" ry="7" fill="#ff5f00" opacity={theme === 'dark' ? 0.4 : 0.12} />
      <rect x="123" y="22" width="52" height="33" rx="2.5" fill={rack} stroke={ink} strokeWidth="0.6" />
      <rect x="126" y="25" width="46" height="27" rx="1" fill={screen} />
      <path d="M129 45c5-6 8 2 13-4s8-3 12-6 9 3 15-4" fill="none" stroke="#ff5f00" strokeWidth="1.8" strokeLinecap="round" />
      <rect x="112" y="55" width="74" height="70" rx="3" fill={rack} stroke={ink} strokeWidth="0.6" />
      {[60, 72, 90, 108].map((y, index) => (
        <rect key={y} x="118" y={y} width="62" height={index === 0 ? 8 : 14} rx="1.5" fill={bay} />
      ))}
      <path d="M122 64h12M122 79h22M122 97h30M122 115h16" stroke="#ff5f00" strokeWidth="2.2" strokeLinecap="round" />
      <rect x="10" y="26" width="66" height="92" rx="7" fill={panel} />
      {[42, 66, 90].map((y, index) => (
        <g key={y}>
          <rect x="18" y={y - 3} width={[22, 28, 18][index]} height="5" rx="2.5" fill={ink} />
          <path d={`M18 ${y + 11}h50`} stroke={ink} strokeWidth="6" strokeDasharray="1.6 1.8" opacity="0.35" />
          <path d={`M18 ${y + 11}h${[24, 38, 31][index]}`} stroke="#ff5f00" strokeWidth="6" strokeDasharray="1.6 1.8" />
        </g>
      ))}
      <rect x="82" y="8" width="76" height="9" rx="4.5" fill={panel} />
      <rect x="84" y="10" width="17" height="5" rx="2.5" fill="#ff5f00" />
    </svg>
  )
}

/** Both themes as pictures to choose from. */
export function ThemeChoice() {
  const theme = useApp((state) => state.theme)
  const name = useId()
  return (
    <div className="theme-choice" role="radiogroup" aria-label="Theme">
      {(['dark', 'light'] as const).map((id) => (
        <label key={id}>
          <input type="radio" name={name} checked={theme === id} onChange={({ target }) => void changeTheme(id, target.parentElement ?? target)} />
          <Preview theme={id} />
          <span>{NAMES[id]}</span>
        </label>
      ))}
    </div>
  )
}
