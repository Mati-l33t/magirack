import type { Attention } from '../data/types'
import { openPage } from '../state/route'
import { ChevronIcon } from './icons'

export function AttentionList({ items, onOpen }: { items: Attention[]; onOpen?: () => void }) {
  return (
    <ul className="attention">
      {items.map(({ id, level, title, page }) => (
        <li key={id} data-level={level}>
          <button
            type="button"
            onClick={() => {
              openPage(page)
              onOpen?.()
            }}
          >
            <span className="status" data-status={level}>
              {title}
            </span>
            <ChevronIcon />
          </button>
        </li>
      ))}
    </ul>
  )
}
