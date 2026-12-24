import { useApp } from '../state/app'
import { canFillDisplay, fillDisplay, useDisplayFilled } from '../state/display'
import { setWall } from '../state/route'
import { ExpandIcon, ShrinkIcon } from './icons'

/** Lets the rack or the overview fill the whole display. */
export function FullScreenButton() {
  const wall = useApp((state) => state.wall)
  const filled = useDisplayFilled()
  // After a reload the page still covers the window, but the browser shows its own bars again.
  const full = wall && (filled || !canFillDisplay)
  const label = full ? 'Leave full screen' : 'Full screen'
  return (
    <button
      type="button"
      className="icon-button"
      aria-label={label}
      data-tip={label}
      onClick={() => {
        if (!full) fillDisplay()
        setWall(!full)
      }}
    >
      {full ? <ShrinkIcon /> : <ExpandIcon />}
    </button>
  )
}
