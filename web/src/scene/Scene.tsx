import { PerformanceMonitor } from '@react-three/drei'
import { Canvas, useThree } from '@react-three/fiber'
import { Suspense, useCallback, useEffect, useState } from 'react'
import { coversRack, useApp } from '../state/app'
import type { Theme } from '../state/app'
import { useBoardPlace } from '../state/consoleScreen'
import { leaveDevice, openRoute } from '../state/route'
import { useSession } from '../state/session'
import { useThemeChange } from '../state/themeChange'
import { Callouts } from './Callouts'
import { CameraRig } from './CameraRig'
import { Effects } from './Effects'
import { Pins } from './pins'
import { PowerSequence } from './power'
import { Racks } from './Rack'
import { compileFor, shadersReady } from './shaders'
import { Shadows } from './shadows'
import { SkinContext, skinFor } from './skin'
import { Studio } from './Studio'
import { useSurfaces } from './surfaces'
import { ThemeStage } from './ThemeStage'

function World({ theme, detailed }: { theme: Theme; detailed: boolean }) {
  const heat = useApp((state) => state.heat)
  const surfaces = useSurfaces()
  const skin = skinFor(theme, heat, surfaces)
  return (
    <SkinContext value={skin}>
      <Studio theme={theme} detailed={detailed} />
      <Racks />
      <Shadows />
    </SkinContext>
  )
}

/** Steps of quality. A device that is too slow for one step gets the one below. */
const SIMPLEST = 0
const SIMPLE = 1
const DETAILED = 2
/** Most pixels to draw at each step. */
const PIXELS = [1_300_000, 3_000_000, 5_500_000]
const SHARPEST = 2

/** A device that turned out to be too slow starts with the lower step for a week. */
const LEARNED = { key: 'magirack-speed', seconds: 7 * 86_400 }

function startingStep() {
  const usual = window.matchMedia('(pointer: coarse)').matches ? SIMPLE : DETAILED
  try {
    const { step, until } = JSON.parse(localStorage.getItem(LEARNED.key) ?? '{}')
    return until > Date.now() / 1000 && step >= SIMPLEST ? Math.min(usual, step) : usual
  } catch {
    return usual
  }
}

function keepStep(step: number) {
  try {
    localStorage.setItem(LEARNED.key, JSON.stringify({ step, until: Date.now() / 1000 + LEARNED.seconds }))
  } catch {
    // Without storage the device is measured again next time.
  }
}

/** Draws every pixel of the display, as long as they are not too many for the step. */
function Sharpness({ step, onChange }: { step: number; onChange: (sharpness: number) => void }) {
  const { width, height } = useThree((state) => state.size)
  useEffect(() => {
    const affordable = Math.sqrt(PIXELS[step] / Math.max(1, width * height))
    onChange(Math.min(window.devicePixelRatio, SHARPEST, Math.max(affordable, 0.8)))
  }, [step, width, height, onChange])
  return null
}

/** The rack is shown after this time even if the browser does not tell that the shaders are ready. */
const PATIENCE_SECONDS = 12

/** Prepares the shaders in the background before the first picture. Otherwise the page would stand still meanwhile. */
function Preparation({ onReady }: { onReady: () => void }) {
  const { gl, scene, camera } = useThree()
  useEffect(() => {
    compileFor(gl, scene, camera)
    const began = performance.now()
    const timer = setInterval(() => {
      const late = performance.now() - began > PATIENCE_SECONDS * 1000
      if (!late && !shadersReady(gl)) return
      clearInterval(timer)
      onReady()
    }, 30)
    return () => clearInterval(timer)
  }, [gl, scene, camera, onReady])
  return null
}

export function Scene() {
  const theme = useApp((state) => state.theme)
  const selected = useApp((state) => state.selected)
  const board = useApp((state) => state.board)
  const quality = useApp((state) => state.quality)
  const open = useSession((state) => state.phase === 'open')
  const hidden = useApp((state) => state.guestKey !== null || state.settings !== null || coversRack(state))
  const covered = (useBoardPlace() === 'window' || hidden) && open
  const changing = useThemeChange((state) => state.next !== null)
  const [capable, setCapable] = useState(startingStep)
  const [sharpness, setSharpness] = useState(1)
  const [preparedFor, setPreparedFor] = useState<boolean | null>(null)
  const step = quality === 'auto' ? capable : quality === 'high' ? DETAILED : SIMPLE
  const detailed = step === DETAILED
  const prepared = preparedFor === detailed
  const show = useCallback(() => setPreparedFor(detailed), [detailed])
  const slowDown = () => {
    const lower = Math.max(SIMPLEST, capable - 1)
    setCapable(lower)
    keepStep(lower)
  }

  return (
    <>
      <Canvas
        className="scene"
        data-shown={prepared}
        shadows="percentage"
        // The scene rests while a dialog, the overview or a full screen page covers it.
        frameloop={!prepared ? 'never' : covered && !changing ? 'demand' : 'always'}
        dpr={sharpness}
        onCreated={({ gl }) => {
          // Asking for errors makes the browser wait for every single shader.
          gl.debug.checkShaderErrors = import.meta.env.DEV
        }}
        camera={{ fov: 32, near: 0.5, far: 220, position: [-7.2, 5.6, 12.6] }}
        gl={{ antialias: false, powerPreference: 'high-performance' }}
        onPointerMissed={() => {
          if (selected) leaveDevice()
          else if (board) openRoute(null)
        }}
        aria-label="3D view of the server rack"
      >
        {/* While the scene rests or its theme changes, the pictures say nothing about the speed of the device. */}
        {prepared && !covered && !changing && quality === 'auto' && <PerformanceMonitor onDecline={slowDown} />}
        <Sharpness step={step} onChange={setSharpness} />
        <Suspense fallback={null}>
          <World theme={theme} detailed={detailed} />
          <Preparation key={String(detailed)} onReady={show} />
        </Suspense>
        <PowerSequence />
        <CameraRig />
        <Pins />
        <Effects theme={theme} detailed={detailed} />
        {prepared && (
          <Suspense fallback={null}>
            <ThemeStage theme={theme} detailed={detailed} resting={covered} />
          </Suspense>
        )}
      </Canvas>
      <Callouts />
    </>
  )
}
