import { useEffect, useRef } from 'react'
import { isDemo } from '../data/source'
import { useApp } from '../state/app'
import { useIdle } from '../state/display'
import { useFrameEdge } from '../state/frame'
import { useRelease } from '../state/release'
import { closeTimeline, openTimeline, useReplay } from '../state/replay'
import { openBoard, openSettings, setWall } from '../state/route'
import { useTelemetry } from '../state/telemetry'
import { OwnBrand } from './Brand'
import { DeviceNav } from './DeviceNav'
import { FullScreenButton } from './FullScreenButton'
import { HeatIcon, HistoryIcon, OverviewIcon, SettingsIcon } from './icons'
import { KeepAwake } from './KeepAwake'
import { openDeviceSettings } from './settings/connectionState'
import { ThemeButton } from './ThemeButton'

/** Tells whether the values on the page are fresh. */
function Freshness() {
  const { ready, problem, past } = useTelemetry()
  if (past) {
    return (
      <button type="button" className="freshness" data-past onClick={closeTimeline}>
        Back to live
      </button>
    )
  }
  if (isDemo || (!ready && !problem) || problem?.setup) return null
  return (
    <span className="freshness" data-lost={problem !== null}>
      {problem ? 'Offline' : 'Live'}
    </span>
  )
}

export function TopBar() {
  const { heat, toggleHeat, board, wall, selected, select, fullscreen, panel } = useApp()
  const looksBack = useReplay((state) => state.open)
  const ready = useTelemetry((state) => state.ready)
  const hasTemperatures = useTelemetry((state) => state.current.hosts.some(({ cpuTemperatures }) => cpuTemperatures.length > 0))
  const update = useRelease((state) => state.status?.available)
  const settingsLabel = update ? `Settings, MagiRack ${update.version} is available` : 'Settings'
  const onRack = selected === null && board === null && panel === null
  const fillsDisplay = wall && onRack
  const idle = useIdle(fillsDisplay)
  const bar = useRef<HTMLElement>(null)
  useFrameEdge(bar, 'top')

  useEffect(() => {
    if (!fillsDisplay) return
    const leave = (event: KeyboardEvent) => event.key === 'Escape' && !event.defaultPrevented && setWall(false)
    document.addEventListener('keydown', leave)
    return () => document.removeEventListener('keydown', leave)
  }, [fillsDisplay])

  return (
    <>
      <header ref={bar} className="topbar" data-idle={idle} data-solid={board !== null || (selected !== null && fullscreen)}>
        <div className="brand">
          <h1>
            <OwnBrand />
          </h1>
          {isDemo && <span className="badge">Demo data</span>}
        </div>
        <DeviceNav />
        <div className="actions">
          <Freshness />
          <div className="tools" data-rack={onRack}>
            {onRack && <FullScreenButton />}
            {ready && board === null && panel === null && (
              <button
                type="button"
                className="icon-button"
                aria-label="Look back in time"
                data-tip="Look back in time"
                aria-pressed={looksBack}
                onClick={looksBack ? closeTimeline : openTimeline}
              >
                <HistoryIcon />
              </button>
            )}
            <button
              type="button"
              className="icon-button"
              aria-label="Overview"
              data-tip="Overview"
              aria-pressed={board !== null}
              onClick={() => (board ? select(null) : openBoard(undefined, wall))}
            >
              <OverviewIcon />
            </button>
            {(hasTemperatures || heat) && (
              <button type="button" className="icon-button" aria-label="Heat view" data-tip="Heat view" aria-pressed={heat} onClick={toggleHeat}>
                <HeatIcon />
              </button>
            )}
            <ThemeButton hasTip />
          </div>
          <button
            type="button"
            className="icon-button"
            aria-label={settingsLabel}
            data-tip={settingsLabel}
            onClick={() => (update ? openSettings('about') : openDeviceSettings())}
          >
            <SettingsIcon />
            {update && <span className="dot" />}
          </button>
        </div>
      </header>
      {fillsDisplay && <KeepAwake />}
    </>
  )
}
