import { useState } from 'react'
import { source } from '../data/source'
import type { App } from '../data/types'
import { ContainerIcon, GlobeIcon, MachineIcon } from './icons'

const FALLBACKS = { app: GlobeIcon, container: ContainerIcon, machine: MachineIcon }

/** Picture of an app, or a general one when it has none. */
export function AppIcon({ icon, fallback = 'app' }: { icon: string; fallback?: keyof typeof FALLBACKS }) {
  const Fallback = FALLBACKS[fallback]
  const [broken, setBroken] = useState<string | null>(null)
  return (
    <span className="app-icon">
      {icon && broken !== icon ? (
        <img src={source.iconUrl(icon)} alt="" loading="lazy" decoding="async" onError={() => setBroken(icon)} />
      ) : (
        <Fallback />
      )}
    </span>
  )
}

/** Links to the apps of a guest. They open in a new tab. */
export function AppLinks({ apps, compact = false }: { apps: App[]; compact?: boolean }) {
  if (apps.length === 0) return null
  return (
    <ul className="app-links" data-compact={compact}>
      {apps.map(({ name, url, icon }, index) => (
        <li key={index}>
          <a href={url} target="_blank" rel="noopener noreferrer" aria-label={`Open ${name}`} data-tip={compact ? name : undefined}>
            <AppIcon icon={icon} />
            {!compact && <span>{name}</span>}
          </a>
        </li>
      ))}
    </ul>
  )
}
