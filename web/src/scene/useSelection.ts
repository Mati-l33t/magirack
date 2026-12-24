import { showsInside, useApp } from '../state/app'
import { useBoardPlace } from '../state/consoleScreen'
import { isLocked, useSession } from '../state/session'

/** What is opened in the rack, whether a page stands next to it, or whether the camera is close to the console. Nothing is while the app is locked. */
export function useSelection() {
  const locked = useSession(isLocked)
  const selected = useApp((state) => state.selected)
  const inside = useApp(showsInside)
  const alerts = useApp((state) => state.alerts)
  const closeUp = useBoardPlace() === 'console'
  return { locked, selected: locked ? null : selected, beside: !locked && (selected !== null || alerts), inside: inside && !locked, closeUp: closeUp && !locked }
}
