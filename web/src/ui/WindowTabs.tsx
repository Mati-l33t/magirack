import type { KeyboardEvent, ReactNode } from 'react'

interface WindowTabsProps<Tab extends string> {
  label: string
  tabs: { id: Tab; name: string }[]
  tab: Tab
  onTab: (tab: Tab) => void
  /** What the opened tab shows. */
  children: ReactNode
}

/** Tabs of a window and the panel below them. */
export function WindowTabs<Tab extends string>({ label, tabs, tab, onTab, children }: WindowTabsProps<Tab>) {
  const switchTab = (event: KeyboardEvent) => {
    const step = { ArrowLeft: -1, ArrowRight: 1 }[event.key]
    if (!step) return
    const index = tabs.findIndex(({ id }) => id === tab)
    const next = tabs[(index + step + tabs.length) % tabs.length].id
    onTab(next)
    document.getElementById(`tab-${next}`)?.focus()
  }
  return (
    <>
      <div className="tabs" role="tablist" aria-label={label} onKeyDown={switchTab}>
        {tabs.map(({ id, name }) => (
          <button
            key={id}
            id={`tab-${id}`}
            type="button"
            role="tab"
            aria-selected={tab === id}
            aria-controls="window-tab-panel"
            tabIndex={tab === id ? 0 : -1}
            onClick={() => onTab(id)}
          >
            {name}
          </button>
        ))}
      </div>
      <div id="window-tab-panel" className="tab-panel" role="tabpanel" aria-labelledby={`tab-${tab}`}>
        {children}
      </div>
    </>
  )
}
