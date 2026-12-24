import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import type { CSSProperties, KeyboardEvent, PointerEvent } from 'react'
import { source } from '../data/source'
import type { PastAlert } from '../data/types'
import { useApp } from '../state/app'
import { useFrameSize } from '../state/frame'
import { summarize } from '../state/hosts'
import { closeTimeline, play, seek, setSpan, SPANS, stopPlaying, useReplay } from '../state/replay'
import type { Frame, Span } from '../state/replay'
import { useNow } from '../state/useNow'
import { useRequest } from '../state/useRequest'
import { span as spell, weekday } from './format'
import { CloseIcon, PauseIcon, PlayIcon } from './icons'
import { Segments } from './Segments'

/** Width of a bar with its gap, in pixels. The styles use the same. */
const PITCH = 4
/** Smallest difference that fills the height, so that a calm rack looks calm. */
const LEAST_RANGE = 0.12
/** This close to the right end the timeline shows the present. */
const PRESENT = 0.985
const ALERT_REFRESH_SECONDS = 60

const OPTIONS = (Object.keys(SPANS) as Span[]).map((id) => ({ id, name: SPANS[id].name }))

/** Processor load of each frame as heights from 0 to 1, or null. */
function heightsOf(frames: Frame[]) {
  const loads = frames.map(({ sample }) => (sample ? summarize(sample.hosts).cpu : null))
  const known = loads.filter((load) => load !== null)
  const low = Math.min(...known)
  const range = Math.max(Math.max(...known) - low, LEAST_RANGE)
  return loads.map((load) => (load === null ? null : 0.22 + ((load - low) / range) * 0.78))
}

/** Lines above the bars where something needed attention. */
function Marks({ alerts, start, length }: { alerts: PastAlert[]; start: number; length: number }) {
  const place = (time: number) => Math.min(1, Math.max(0, (time - start) / length))
  return alerts
    .toSorted((a, b) => Number(a.level === 'failed') - Number(b.level === 'failed'))
    .map(({ id, level, startedAt, endedAt }) => {
      const [from, to] = [place(startedAt), endedAt === null ? 1 : place(endedAt)]
      return <b key={id} data-level={level} style={{ left: `${from * 100}%`, width: `${(to - from) * 100}%` }} />
    })
}

function Track() {
  const { frames, position, span } = useReplay()
  const track = useRef<HTMLDivElement>(null)
  const [bars, setBars] = useState(0)
  const { step, count } = SPANS[span]
  const start = frames[0].start
  const length = step * count
  const { data: alerts } = useRequest(`timeline alerts ${start}`, () => source.pastAlerts(start, start + length), ALERT_REFRESH_SECONDS)

  useLayoutEffect(() => {
    const element = track.current
    if (!element) return
    const observer = new ResizeObserver(() => setBars(Math.floor(element.clientWidth / PITCH)))
    observer.observe(element)
    return () => observer.disconnect()
  }, [])

  const heights = heightsOf(frames)
  const frameOf = (bar: number) => Math.floor((bar * count) / bars)
  const live = position >= count
  const place = live ? 1 : (position + 0.5) / count

  const follow = ({ clientX, currentTarget }: PointerEvent) => {
    const { left, width } = currentTarget.getBoundingClientRect()
    const ratio = (clientX - left) / width
    seek(ratio >= PRESENT ? count : Math.floor(ratio * count))
  }
  const press = (event: PointerEvent<HTMLDivElement>) => {
    if (event.button !== 0) return
    event.currentTarget.setPointerCapture(event.pointerId)
    stopPlaying()
    follow(event)
  }
  const move = (event: KeyboardEvent) => {
    const page = Math.round(count / 12)
    const target = {
      ArrowLeft: position - 1,
      ArrowRight: position + 1,
      PageUp: position - page,
      PageDown: position + page,
      Home: 0,
      End: count,
    }[event.key]
    if (target === undefined) return
    event.preventDefault()
    stopPlaying()
    seek(target)
  }

  return (
    <div
      ref={track}
      className="track"
      role="slider"
      tabIndex={0}
      aria-label="Time"
      aria-valuemin={0}
      aria-valuemax={count}
      aria-valuenow={position}
      aria-valuetext={live ? 'Now' : weekday(frames[position].start)}
      onPointerDown={press}
      onPointerMove={(event) => event.currentTarget.hasPointerCapture(event.pointerId) && follow(event)}
      onKeyDown={move}
    >
      <div className="track-bars" aria-hidden="true">
        {Array.from({ length: bars }, (_, bar) => {
          const frame = frameOf(bar)
          const height = heights[frame]
          return (
            <i
              key={bar}
              data-waiting={frames[frame].sample === undefined}
              data-missing={height === null}
              data-passed={frame <= position}
              style={height === null ? undefined : ({ '--level': height.toFixed(3) } as CSSProperties)}
            />
          )
        })}
      </div>
      <div className="track-marks" aria-hidden="true">
        <Marks alerts={alerts ?? []} start={start} length={length} />
      </div>
      <span className="track-cursor" style={{ left: `${place * 100}%` }} aria-hidden="true" />
    </div>
  )
}

/** The time that the app shows. */
function Moment() {
  const { frames, position, error } = useReplay()
  const now = useNow()
  const frame = frames[position]
  const missing = frame?.sample === null
  const waiting = useReplay((state) => state.loading)
  const recorded = waiting || frames.some(({ sample }) => sample)
  const time = frame?.sample?.time ?? frame?.start
  const age = time === undefined ? 0 : now - time
  let note = recorded ? 'Drag to look back' : 'The recording has just started'
  if (error) note = error
  else if (missing) note = 'Nothing recorded at this time'
  else if (frame) note = `${spell(age)} ago`
  return (
    <div className="timeline-moment" data-failed={error !== null}>
      <strong>{time === undefined ? 'Now' : weekday(time)}</strong>
      <small>{note}</small>
    </div>
  )
}

/** Goes back in time. It lies below the rack, and the whole app follows it. */
export function Timeline() {
  const open = useReplay((state) => state.open)
  return open && <OpenTimeline />
}

function OpenTimeline() {
  const { span, playing } = useReplay()
  const beside = useApp((state) => state.selected !== null)
  const { left, bottom } = useFrameSize()
  const bar = useRef<HTMLElement>(null)

  useLayoutEffect(() => {
    const element = bar.current
    if (!element) return
    const root = document.documentElement
    const measure = () => {
      useFrameSize.setState({ timeline: element.offsetHeight })
      root.style.setProperty('--timeline', `${element.offsetHeight}px`)
    }
    const observer = new ResizeObserver(measure)
    observer.observe(element)
    measure()
    return () => {
      observer.disconnect()
      useFrameSize.setState({ timeline: 0 })
      root.style.removeProperty('--timeline')
    }
  }, [])
  useEffect(() => {
    // It goes first, because the page below closes with the same key.
    const leave = (event: globalThis.KeyboardEvent) => {
      if (event.key !== 'Escape' || event.defaultPrevented) return
      event.preventDefault()
      closeTimeline()
    }
    document.addEventListener('keydown', leave, true)
    return () => document.removeEventListener('keydown', leave, true)
  }, [])

  return (
    <section
      ref={bar}
      className="timeline glass"
      aria-label="Timeline"
      data-beside={beside}
      style={{ '--covered-left': `${left}px`, '--covered-bottom': `${bottom}px` } as CSSProperties}
    >
      <header>
        <button type="button" className="play" aria-label={playing ? 'Pause' : 'Play'} data-tip={playing ? 'Pause' : 'Play'} onClick={playing ? stopPlaying : play}>
          {playing ? <PauseIcon /> : <PlayIcon />}
        </button>
        <Moment />
        <Segments label="Length of the timeline" options={OPTIONS} value={span} onChange={setSpan} />
        <button type="button" className="icon-button" aria-label="Close the timeline" data-tip="Back to live" onClick={closeTimeline}>
          <CloseIcon />
        </button>
      </header>
      <Track />
    </section>
  )
}
