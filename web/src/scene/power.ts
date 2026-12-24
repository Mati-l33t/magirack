import { useFrame } from '@react-three/fiber'
import { useEffect, useRef } from 'react'
import { MathUtils } from 'three'
import { prefersReducedMotion } from '../state/motion'
import { isLocked, useSession } from '../state/session'
import { STRIPS } from './daylight'

const STARTUP_SECONDS = 2.4
const LAMPS_SECONDS = 2.8
const SHUTDOWN_SECONDS = 0.5
const ALARM_SECONDS = 0.9
/** Share of the startup that passes before the top of the rack comes on. */
const CLIMB = 0.68

/** Read and changed on every frame, so it lives outside of the component state. */
export const power = {
  /** From 0 in standby to 1 when everything runs. */
  level: 0,
  /** From 0 to 1 while the lamps of the room come on, before the rack itself has power. */
  lamps: 0,
  /** From 1 right after a failed sign-in down to 0. */
  alarm: 0,
  /** Height of the rack. */
  height: 1,
}

/** Power at a height in the rack. It arrives from the bottom up, and lights flicker as they come on. */
export function powerAt(height: number) {
  const progress = MathUtils.clamp((power.level - (height / power.height) * CLIMB) / (1 - CLIMB), 0, 1)
  const flickers = progress > 0 && progress < 0.8 && Math.sin(progress * 41) < -0.1
  return flickers ? progress * 0.2 : progress
}

/** How far the light has climbed up the rack, from 0 to 1. */
export const climbed = () => Math.max(MathUtils.clamp(power.level / CLIMB, 0, 1), STRIPS(power.lamps))

/** Slow breathing of the standby light, between 0 and 1. */
export const breath = (time: number) => (prefersReducedMotion() ? 0.7 : 0.5 + 0.5 * Math.sin(time * 1.7))

/** Lights the room when somebody starts to type, starts the rack after signing in, and puts all of it back in standby when locked. */
export function PowerSequence() {
  const phase = useSession((state) => state.phase)
  const rejections = useSession((state) => state.rejections)
  const starting = useRef(false)
  /** Somebody is about to sign in. */
  const awake = useRef(false)
  const typing = useSession((state) => state.typed > 0)

  useEffect(() => {
    if (phase === 'opening') starting.current = true
    else if (phase === 'open' && !starting.current) power.level = 1
    else if (isLocked({ phase })) starting.current = false
  }, [phase])
  useEffect(() => {
    if (typing) awake.current = true
    else if (phase === 'open') awake.current = false
  }, [typing, phase])
  useEffect(() => {
    if (rejections > 0) power.alarm = 1
  }, [rejections])

  useFrame((_, delta) => {
    const passed = Math.min(delta, 0.1)
    power.alarm = Math.max(0, power.alarm - passed / ALARM_SECONDS)
    if (isLocked({ phase }) && !awake.current) power.lamps = Math.max(0, power.lamps - passed / SHUTDOWN_SECONDS)
    else power.lamps = prefersReducedMotion() ? 1 : Math.min(1, power.lamps + passed / LAMPS_SECONDS)
    if (isLocked({ phase })) power.level = Math.max(0, power.level - passed / SHUTDOWN_SECONDS)
    else power.level = prefersReducedMotion() ? 1 : Math.min(1, power.level + passed / STARTUP_SECONDS)
  })
  return null
}
