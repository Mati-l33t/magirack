import { useEffect } from 'react'
import type { ReactNode } from 'react'
import { useApp } from '../state/app'
import { leaveDevice, openSettings } from '../state/route'
import type { SettingsSection } from '../state/route'
import { useIsOwner } from '../state/session'
import { BackIcon, SettingsIcon } from './icons'

interface PanelPageProps {
  title: string
  detail: string
  icon: ReactNode
  /** Whether everything is fine, or undefined while nobody knows. */
  fine: boolean | undefined
  /** Part of the settings that belongs to the page, with the name of its button. */
  settings: SettingsSection
  settingsName: string
  children: ReactNode
}

/** Page next to the rack that is not about a device in it. */
export function PanelPage({ title, detail, icon, fine, settings, settingsName, children }: PanelPageProps) {
  const owner = useIsOwner()

  useEffect(() => {
    const leave = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !event.defaultPrevented && useApp.getState().settings === null) leaveDevice()
    }
    document.addEventListener('keydown', leave)
    return () => document.removeEventListener('keydown', leave)
  }, [])

  return (
    <article className="page glass" aria-label={title}>
      <header>
        <button type="button" className="icon-button" aria-label="Back" onClick={leaveDevice}>
          <BackIcon />
        </button>
        <span className="page-icon" data-online={fine}>
          {icon}
        </span>
        <div>
          <h2>{title}</h2>
          <p>{detail}</p>
        </div>
        {owner && (
          <button type="button" className="button page-settings" onClick={() => openSettings(settings)}>
            <SettingsIcon />
            {settingsName}
          </button>
        )}
      </header>
      <div className="page-body">{children}</div>
    </article>
  )
}
