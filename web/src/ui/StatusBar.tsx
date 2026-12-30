import { useRef } from 'react'
import type { CSSProperties } from 'react'
import { coversRack, useApp } from '../state/app'
import { useWindowFits } from '../state/consoleScreen'
import { useFrameEdge, useFrameSize } from '../state/frame'
import { useOpenedHost } from '../state/hosts'
import { useRelease } from '../state/release'
import { isServer, openSettings } from '../state/route'
import { useIsOwner } from '../state/session'
import { useTelemetry } from '../state/telemetry'
import { RackSwitch } from './RackSwitch'
import { moment } from './format'
import { CloseIcon, HeatIcon } from './icons'

function UpdateNotice() {
  const update = useRelease((state) => state.status?.available)
  const { hiddenUpdate, hideUpdate } = useApp()
  if (!update || update.version === hiddenUpdate) return null
  return (
    <div className="update-notice">
      <button type="button" className="notice" data-level="news" onClick={() => openSettings('about')}>
        <span aria-hidden="true">↑</span>
        MagiRack {update.version} is available
      </button>
      <button type="button" aria-label="Hide this note" onClick={() => hideUpdate(update.version)}>
        <CloseIcon />
      </button>
    </div>
  )
}

const isNarrow = (width: number) => width < 900
const NO_BAR = { current: null }

function Welcome() {
  const card = useRef<HTMLElement>(null)
  // On small windows the rack moves up, so that the card does not hide it.
  useFrameEdge(useWindowFits(isNarrow) ? card : NO_BAR, 'bottom')
  const owner = useIsOwner()
  return (
    <section ref={card} className="welcome">
      <h2>Your rack is ready</h2>
      <p>{owner ? 'Connect your first device to fill it with live data.' : 'Nothing is connected yet.'}</p>
      {owner && (
        <button type="button" className="button primary" onClick={() => openSettings('add')}>
          Add a device
        </button>
      )}
    </section>
  )
}

/** Notes and buttons that belong to what the rack shows. */
export function StatusBar() {
  const lost = useTelemetry((state) => state.problem)
  const opened = useOpenedHost()
  const problem = lost ?? opened?.problem
  const { heat, toggleHeat, selected, board, panel } = useApp()
  const covered = useApp(coversRack)
  const { left, bottom, timeline } = useFrameSize()
  const beside = selected !== null || panel !== null
  const welcomes = Boolean(problem?.setup) && !beside
  const hasTemperatures = opened !== null && opened.cpuTemperatures.length > 0

  if (board) return null
  return (
    <footer
      className="statusbar"
      data-page={beside}
      data-fullscreen={covered}
      style={{ '--covered-left': `${left}px`, '--covered-bottom': `${welcomes ? 0 : bottom + timeline}px` } as CSSProperties}
    >
      {heat && !covered && (
        <div className="heat-scale" role="img" aria-label="Colour scale from 20 to 85 degrees Celsius">
          <span>20 °C</span>
          <i />
          <span>85 °C</span>
        </div>
      )}
      {selected !== null && isServer(selected) && !covered && (heat || hasTemperatures) && (
        <button type="button" className="look-inside" onClick={toggleHeat}>
          <HeatIcon />
          {heat ? 'Close the server' : 'Look inside'}
        </button>
      )}
      {welcomes && <Welcome />}
      {problem && !problem.setup && (
        <p className="notice" data-level="failed" role="alert">
          <span aria-hidden="true">!</span>
          {problem.title} since {moment(problem.since)}
        </p>
      )}
      {!beside && <UpdateNotice />}
      <RackSwitch />
    </footer>
  )
}
