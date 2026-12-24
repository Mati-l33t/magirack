import type { ReactNode } from 'react'
import { useApp } from '../state/app'
import { openSection } from '../state/route'
import type { DeviceId } from '../state/route'
import { MarkedNav } from './MarkedNav'

export interface PageSection {
  /** Last part of the address. It is empty for the first section. */
  id: string
  name: string
  body: () => ReactNode
  /** Number next to the name, left out when it is zero. */
  count?: number | null
}

/** On phones the tabs can be wider than the screen. */
const showTab = (tab: HTMLElement | null) => {
  tab?.scrollIntoView({ block: 'nearest', inline: 'center' })
}

/** Tabs of a device page and the opened section. */
export function PageTabs({ device, label, sections }: { device: DeviceId; label: string; sections: PageSection[] }) {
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
            ref={id === current.id ? showTab : undefined}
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
