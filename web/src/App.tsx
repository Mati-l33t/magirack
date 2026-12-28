import { lazy, Suspense, useEffect, useState } from 'react'
import { isDemo } from './data/source'
import { followRoute, useApp } from './state/app'
import { useConsoleScreen } from './state/consoleScreen'
import { watchReleases } from './state/release'
import { followReplay } from './state/replay'
import { isLocked, useSession } from './state/session'
import { startFeed, useTelemetry } from './state/telemetry'
import { AlertsPage } from './ui/AlertsPage'
import { Board } from './ui/board/Board'
import { DevicePage } from './ui/DevicePage'
import { GuestDialog } from './ui/guest/GuestDialog'
import { Loading } from './ui/Loading'
import { SceneBoundary } from './ui/SceneBoundary'
import { SettingsPage } from './ui/settings/SettingsPage'
import { SignIn } from './ui/SignIn'
import { StatusBar } from './ui/StatusBar'
import { Timeline } from './ui/Timeline'
import { TopBar } from './ui/TopBar'
import { Vitals } from './ui/Vitals'
import { WebsitesPage } from './ui/WebsitesPage'

/** The sign-in form waits for the rack, so that both appear together. After this time it comes alone. */
const PATIENCE_MS = 10_000

const Scene = lazy(() => import('./scene/Scene').then((module) => ({ default: module.Scene })))

export default function App() {
  const theme = useApp((state) => state.theme)
  const check = useSession((state) => state.check)
  const locked = useSession(isLocked)
  const ready = useTelemetry((state) => state.ready)
  const open = useSession((state) => state.phase === 'open')
  const wallBoard = useApp((state) => state.wall && state.board !== null)
  const showsVitals = useApp((state) => state.selected === null && state.board === null && state.panel === null) && ready
  const checking = useSession((state) => state.phase === 'checking')
  // The overview on a display on the wall does not load the rack before somebody looks at it.
  const [rack, setRack] = useState(false)
  if (!rack && !(wallBoard && (open || checking))) setRack(true)

  const drawn = useConsoleScreen((state) => state.ready)
  const failed = useConsoleScreen((state) => state.failed)
  const [late, setLate] = useState(false)
  const loading = rack && !drawn && !failed

  useEffect(() => {
    const timer = setTimeout(() => setLate(true), PATIENCE_MS)
    return () => clearTimeout(timer)
  }, [])
  useEffect(() => void check(), [check])
  useEffect(() => (locked ? undefined : startFeed()), [locked])
  useEffect(() => (open ? followRoute() : undefined), [open])
  useEffect(() => (open ? followReplay() : undefined), [open])
  useEffect(() => (open && !isDemo ? watchReleases() : undefined), [open])
  useEffect(() => {
    document.documentElement.dataset.theme = theme
    document.querySelector('meta[name="theme-color"]')?.setAttribute('content', theme === 'dark' ? '#0a0a0b' : '#ffffff')
  }, [theme])

  return (
    <>
      <div className="stage" inert={locked}>
        {rack && (
          <SceneBoundary>
            <Suspense fallback={null}>
              <Scene />
            </Suspense>
          </SceneBoundary>
        )}
        {loading && !(locked && late) && <Loading />}
      </div>
      {open ? (
        <>
          <TopBar />
          <StatusBar />
          {showsVitals && <Vitals />}
          <Board />
          <DevicePage />
          <AlertsPage />
          <WebsitesPage />
          <Timeline />
          <GuestDialog />
          <SettingsPage />
        </>
      ) : (
        <SignIn waiting={loading && !late} />
      )}
    </>
  )
}
