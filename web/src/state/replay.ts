import { create } from 'zustand'
import { source } from '../data/source'
import type { Telemetry } from '../data/types'
import { readRoute } from './route'
import { goLive, showPast } from './telemetry'

/**
 * Looking back in time. The timeline is a row of frames, one for each period, and the whole app shows the state of the
 * rack at the end of the chosen one. The live data goes on in the background.
 */

export type Span = 'hour' | 'day' | 'week' | 'month'

/** Seconds that a frame stands for, and how many there are. */
export const SPANS: Record<Span, { name: string; step: number; count: number }> = {
  hour: { name: 'Hour', step: 60, count: 60 },
  day: { name: 'Day', step: 600, count: 144 },
  week: { name: 'Week', step: 3600, count: 168 },
  month: { name: 'Month', step: 21_600, count: 120 },
}

/** Frames of one request. */
const CHUNK = 48
/** Frames before the shown one that charts get. */
const CHART_FRAMES = 60
const PLAY_MS = 220

export interface Frame {
  /** Start of the period, in seconds. */
  start: number
  /** Null where nothing was recorded, and left out until it is loaded. */
  sample?: Telemetry | null
}

interface Replay {
  open: boolean
  span: Span
  frames: Frame[]
  /** Position on the timeline. The end of the row is the present. */
  position: number
  playing: boolean
  loading: boolean
  error: string | null
}

const CLOSED: Omit<Replay, 'span'> = { open: false, frames: [], position: 0, playing: false, loading: false, error: null }

export const useReplay = create<Replay>(() => ({ ...CLOSED, span: 'day' }))

const now = () => Date.now() / 1000

/** Changes with every new timeline, so that late answers for an old one are ignored. */
let generation = 0
let timer = 0

function emptyFrames(span: Span, end: number): Frame[] {
  const { step, count } = SPANS[span]
  const last = Math.floor(end / step)
  return Array.from({ length: count }, (_, index) => ({ start: (last - count + 1 + index) * step }))
}

/** The nearest recorded frame at or before a position, so that a pause in the recording keeps the last known state. */
function frameAt(frames: Frame[], position: number) {
  for (let index = Math.min(position, frames.length - 1); index >= 0; index--) {
    const { sample } = frames[index]
    if (sample) return { index, sample }
    if (sample === undefined) return null
  }
  return null
}

/** Shows the state at the current position in the whole app. */
function show() {
  const { open, frames, position, span } = useReplay.getState()
  if (!open) return
  if (position >= frames.length) return goLive()
  const found = frameAt(frames, position)
  if (!found) return
  const earlier = frames.slice(Math.max(0, found.index - CHART_FRAMES + 1), found.index + 1)
  showPast({ current: found.sample, history: earlier.flatMap(({ sample }) => sample ?? []), window: SPANS[span].step * CHART_FRAMES })
}

/** Loads the frames from the newest to the oldest, because people start at the right end. */
async function load() {
  const mine = ++generation
  const { frames, span } = useReplay.getState()
  const { step } = SPANS[span]
  useReplay.setState({ loading: true, error: null })
  try {
    for (let end = frames.length; end > 0; end -= CHUNK) {
      const begin = Math.max(0, end - CHUNK)
      const samples = await source.moments(frames[begin].start, step, end - begin)
      if (mine !== generation) return
      useReplay.setState((state) => ({
        frames: state.frames.map((frame, index) => (index >= begin && index < end ? { ...frame, sample: samples[index - begin] ?? null } : frame)),
      }))
      show()
    }
  } catch (problem) {
    if (mine === generation) useReplay.setState({ error: (problem as Error).message })
  }
  if (mine !== generation) return
  useReplay.setState({ loading: false })
  // The chosen time can turn out to be from before the recording.
  if (!useReplay.getState().error) seek(useReplay.getState().position)
}

function begin(span: Span, end: number, moment: number | null) {
  clearInterval(timer)
  const frames = emptyFrames(span, end)
  const position = moment === null ? frames.length : frames.findLastIndex(({ start }) => start <= moment)
  useReplay.setState({ open: true, span, frames, position: Math.max(0, position), playing: false })
  if (moment === null) goLive()
  void load()
}

/** Opens the timeline at the present. */
export const openTimeline = () => begin(useReplay.getState().span, now(), null)

/** Whether a time is still on the longest timeline. */
export const reachesBack = (time: number) => now() - time < SPANS.month.step * (SPANS.month.count - 1)

/** Opens the timeline at a time, with the shortest span that reaches back to it. */
export function openMoment(time: number) {
  const age = now() - time
  const span = (Object.keys(SPANS) as Span[]).find((id) => age < SPANS[id].step * (SPANS[id].count - 1)) ?? 'month'
  begin(span, now(), time)
}

/** The shown time stays the same when it is still on the new timeline. */
export function setSpan(span: Span) {
  const { frames, position } = useReplay.getState()
  const shown = frames[position]
  const { step, count } = SPANS[span]
  begin(span, now(), shown && now() - shown.start < step * (count - 1) ? shown.start : null)
}

export function closeTimeline() {
  generation++
  clearInterval(timer)
  useReplay.setState(CLOSED)
  goLive()
}

/** The first recorded frame, or the present when there is none. Until everything is loaded nobody knows it. */
function earliest({ frames, loading }: Replay) {
  if (loading) return 0
  const first = frames.findIndex(({ sample }) => sample)
  return first < 0 ? frames.length : first
}

export function seek(position: number) {
  const state = useReplay.getState()
  useReplay.setState({ position: Math.min(state.frames.length, Math.max(earliest(state), position)) })
  show()
}

export function stopPlaying() {
  clearInterval(timer)
  useReplay.setState({ playing: false })
}

/** Runs from the current position to the present. From the present it starts at the first recorded frame. */
export function play() {
  const { frames, position } = useReplay.getState()
  if (position >= frames.length) seek(Math.max(0, frames.findIndex(({ sample }) => sample)))
  clearInterval(timer)
  useReplay.setState({ playing: true })
  timer = window.setInterval(() => {
    const state = useReplay.getState()
    // It waits for frames that are still on their way.
    if (state.frames[state.position + 1]?.sample === undefined && state.loading) return
    seek(state.position + 1)
    if (state.position + 1 >= state.frames.length) stopPlaying()
  }, PLAY_MS)
}

/** Popups, the overview, the alerts, the websites and the settings are about the present. */
export function followReplay() {
  const leave = () => {
    const { guestKey, nasItem, settings, board, panel } = readRoute()
    if (useReplay.getState().open && (guestKey || nasItem || settings || board || panel)) closeTimeline()
  }
  window.addEventListener('hashchange', leave)
  return () => {
    window.removeEventListener('hashchange', leave)
    if (useReplay.getState().open) closeTimeline()
  }
}
