import type { ReactNode } from 'react'
import { useApp } from '../state/app'
import { openSection } from '../state/route'
import type { DeviceId } from '../state/route'
import { useIsOwner } from '../state/session'
import { MarkedNav } from './MarkedNav'

export interface PageSection {
  /** Last part of the address. It is empty for the first section. */
  id: string
  name: string
  body: () => ReactNode
  /** Number next to the name, left out when it is zero. */
  count?: number | null
  /** Logs can have private things in them, so only the owner sees them. */
  ownerOnly?: boolean
}

/** Tabs of a device page and the opened section. */
export function PageTabs({ device, label, sections: all }: { device: DeviceId; label: string; sections: PageSection[] }) {
  const owner = useIsOwner()
  const sections = all.filter(({ ownerOnly }) => owner || !ownerOnly)
  const section = useApp((state) => state.section)
  const current = sections.find(({ id }) => id === section) ?? sections[0]
  const { body: Body } = current
  return (
    <>
      <MarkedNav className="page-tabs" label={label}>
        {sections.map(({ id, name, count }) => (
          <button
            key={id}
            type="button"
            aria-current={id === current.id ? 'page' : undefined}
            onClick={() => openSection(device, id)}
          >
            {name}
            {count ? <small>{count}</small> : null}
          </button>
        ))}
      </MarkedNav>
      <div key={current.id} className="page-body">
        <Body />
      </div>
    </>
  )
}
