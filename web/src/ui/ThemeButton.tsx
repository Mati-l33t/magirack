import { useApp } from '../state/app'
import { changeTheme, useThemeChange } from '../state/themeChange'

/** A sun that turns into a moon. It shows what the button leads to. */
export function ThemeButton({ className = '', hasTip = false }: { className?: string; hasTip?: boolean }) {
  const theme = useApp((state) => state.theme)
  const next = theme === 'dark' ? 'light' : 'dark'
  const waiting = useThemeChange((state) => state.next === next)
  const label = `Use ${next} theme`
  return (
    <button
      type="button"
      className={`icon-button ${className}`}
      aria-label={label}
      data-tip={hasTip ? label : undefined}
      onClick={({ currentTarget }) => void changeTheme(next, currentTarget)}
    >
      <svg
        className="theme-icon" data-shows={next === 'light' ? 'sun' : 'moon'} data-waiting={waiting}
        width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor"
        strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"
      >
        <circle className="theme-sun" cx="12" cy="12" r="4" />
        <path
          className="theme-rays"
          d="M12 2.5v2M12 19.5v2M2.5 12h2M19.5 12h2M5.3 5.3l1.4 1.4M17.3 17.3l1.4 1.4M5.3 18.7l1.4-1.4M17.3 6.7l1.4-1.4"
        />
        <path className="theme-moon" d="M20 14.2A8 8 0 0 1 9.8 4a8 8 0 1 0 10.2 10.2Z" />
      </svg>
    </button>
  )
}
