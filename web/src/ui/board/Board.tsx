import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useApp } from '../../state/app'
import { boardSize, useBoardPlace, useConsoleScreen } from '../../state/consoleScreen'
import { useIdle } from '../../state/display'
import { prefersReducedMotion } from '../../state/motion'
import { openBoard, openPage, openRoute, openSettings, setWall } from '../../state/route'
import type { BoardId } from '../../state/route'
import { useIsOwner } from '../../state/session'
import { useTelemetry } from '../../state/telemetry'
import { useRackAttention } from '../../state/useAttention'
import { useNow } from '../../state/useNow'
import { clock, moment } from '../format'
import { FullScreenButton } from '../FullScreenButton'
import { CloseIcon, Logo } from '../icons'
import { KeepAwake } from '../KeepAwake'
import { AllServers } from './AllServers'
import { useBoardDevices } from './devices'
import { LiveMap } from './LiveMap'

const PAGES: { id: BoardId; name: string }[] = [
  { id: 'servers', name: 'All servers' },
  { id: 'map', name: 'Live map' },
]

const FIRST_PROBLEMS = 3

function Clock() {
  return <time>{clock(useNow())}</time>
}

/** Everything that needs a look, in one line. */
function Summary() {
  const attention = useRackAttention()
  const problem = useTelemetry((state) => state.problem)
  const [all, setAll] = useState(false)
  const shown = all ? attention : attention.slice(0, FIRST_PROBLEMS)
  const more = attention.length - shown.length
  return (
    <div className="board-summary">
      {problem && (
        <p className="status" data-status="failed" role="alert">
          {problem.title} since {moment(problem.since)}
        </p>
      )}
      {shown.map(({ id, level, title, page }) => (
        <button key={id} type="button" className="status" data-status={level} onClick={() => openPage(page)}>
          {title}
        </button>
      ))}
      {more > 0 && (
        <button type="button" onClick={() => setAll(true)}>
          {more} more
        </button>
      )}
      {!problem && attention.length === 0 && (
        <p className="status" data-status="ok">
          Everything is fine
        </p>
      )}
    </div>
  )
}

function Content({ board }: { board: BoardId }) {
  const ready = useTelemetry((state) => state.ready)
  const problem = useTelemetry((state) => state.problem)
  const devices = useBoardDevices()
  const owner = useIsOwner()
  if (problem?.setup) {
    return (
      <div className="board-empty">
        <p>Nothing is connected yet</p>
        {owner && (
          <button type="button" className="button primary" onClick={() => openSettings('add')}>
            Add a device
          </button>
        )}
      </div>
    )
  }
  if (!ready) return <p className="board-empty">{problem ? problem.title : 'Waiting for data'}</p>
  return (
    <>
      <Summary />
      {board === 'map' ? <LiveMap devices={devices} /> : <AllServers devices={devices} />}
    </>
  )
}

/** Time in which the overview goes back into the screen of the console, as in board.css. */
const LEAVING_MS = 620

interface OpenBoardProps {
  board: BoardId
  place: 'console' | 'window'
  leaving: boolean
}

function OpenBoard({ board, place, leaving }: OpenBoardProps) {
  const wall = useApp((state) => state.wall)
  const ready = useConsoleScreen((state) => state.ready)
  const idle = useIdle(wall)
  const page = useRef<HTMLDivElement>(null)
  const onConsole = place === 'console'
  // The first page fills slowly, because the camera is still on its way. The next ones appear faster.
  const [first] = useState(board)
  const [arriving, setArriving] = useState(true)
  if (arriving && board !== first) setArriving(false)

  // In front of the whole app it grows out of the screen of the console.
  useLayoutEffect(() => {
    const element = page.current
    const screen = onConsole ? null : useConsoleScreen.getState().locate?.()
    if (!element || !screen) return
    const { top, right, bottom, left } = screen
    element.style.setProperty('--screen', `inset(${top}px ${right}px ${bottom}px ${left}px round 4px)`)
    element.dataset.grows = 'true'
    return () => {
      element.style.removeProperty('--screen')
      delete element.dataset.grows
    }
  }, [onConsole])

  // The scene lays the page onto the screen of the console.
  useEffect(() => {
    const element = page.current
    if (!onConsole || !element) return
    const resize = () => {
      const { width, height } = boardSize(window.innerWidth, window.innerHeight)
      element.style.width = `${width}px`
      element.style.height = `${height}px`
    }
    resize()
    window.addEventListener('resize', resize)
    useConsoleScreen.setState({ page: element })
    return () => {
      window.removeEventListener('resize', resize)
      element.removeAttribute('style')
      delete element.dataset.seen
      useConsoleScreen.setState({ page: null })
    }
  }, [onConsole])

  useEffect(() => {
    if (leaving) return
    const leave = (event: KeyboardEvent) => {
      if (event.key !== 'Escape' || event.defaultPrevented) return
      if (wall) setWall(false)
      else openRoute(null)
    }
    document.addEventListener('keydown', leave)
    return () => document.removeEventListener('keydown', leave)
  }, [wall, leaving])

  return (
    <div
      ref={page}
      className="board"
      data-place={place}
      data-waiting={onConsole && !ready}
      data-arriving={arriving}
      data-leaving={leaving}
      data-idle={idle}
      inert={leaving}
    >
      <div className="board-page">
        <header>
          <Logo />
          <nav aria-label="Overview">
            {PAGES.map(({ id, name }) => (
              <button key={id} type="button" aria-current={id === board ? 'page' : undefined} onClick={() => openBoard(id, wall)}>
                {name}
              </button>
            ))}
          </nav>
          <div className="board-actions">
            <FullScreenButton />
            <button type="button" className="icon-button" aria-label="Back to the rack" data-tip="Back to the rack" onClick={() => openRoute(null)}>
              <CloseIcon />
            </button>
          </div>
          <Clock />
        </header>
        <Content board={board} />
        {wall && !leaving && <KeepAwake />}
      </div>
    </div>
  )
}

/** Overview of all devices, on the screen of the rack console or on the whole display. */
export function Board() {
  const board = useApp((state) => state.board)
  const place = useBoardPlace()
  const [shown, setShown] = useState<{ board: BoardId; place: 'console' | 'window' } | null>(null)
  if (board && place && (board !== shown?.board || place !== shown.place)) setShown({ board, place })
  const leaving = board === null

  useEffect(() => {
    if (!leaving) return
    const timer = setTimeout(() => setShown(null), prefersReducedMotion() ? 0 : LEAVING_MS)
    return () => clearTimeout(timer)
  }, [leaving])

  return shown && <OpenBoard {...shown} leaving={leaving} />
}
