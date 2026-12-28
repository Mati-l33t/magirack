import { useMemo, useRef, useState } from 'react'
import type { CSSProperties, PointerEvent } from 'react'
import type { Telemetry } from '../data/types'
import { useApp } from '../state/app'
import { useFrameEdge } from '../state/frame'
import { summarize, titleOf } from '../state/hosts'
import { openPanel } from '../state/route'
import { useTelemetry } from '../state/telemetry'
import { useRackAttention } from '../state/useAttention'
import { courseOf, slotAge } from './course'
import { BAR_PITCH, Course, Scale, Seats } from './Figures'
import type { CourseRange } from './Figures'
import { bytes, degrees, megabits, percent, watts, weekday } from './format'
import { heatRatio } from './heat'
import { AlertIcon, CheckIcon, ChevronIcon } from './icons'
import { Reading } from './Reading'

function Alerts() {
  const items = useRackAttention()
  const [first] = items
  return (
    <div className="alerts">
      <button type="button" data-level={first?.level ?? 'none'} onClick={() => openPanel('alerts')}>
        {first ? <AlertIcon /> : <CheckIcon />}
        <span>
          <strong>{first ? `${items.length} ${items.length === 1 ? 'alert' : 'alerts'}` : 'No alerts'}</strong>
          {first && <small>{first.title}</small>}
        </span>
        <ChevronIcon />
      </button>
    </div>
  )
}

type Figure =
  | ({ kind: 'course'; read: (sample: Telemetry) => number | null; format: (value: number) => string } & CourseRange)
  | { kind: 'scale'; ratio: number; limit?: number }
  | { kind: 'seats'; used: number; total: number }

interface Vital {
  id: string
  label: string
  value: string
  /** Says more about the value where there is room. A course shows its highest value instead. */
  note?: string
  figure: Figure
}

/** The unit is only repeated when it differs. */
function share(used: number, total: number) {
  const [whole, part] = [bytes(total), bytes(used)]
  const unit = whole.slice(whole.indexOf(' '))
  return `${part.endsWith(unit) ? part.slice(0, -unit.length) : part} of ${whole}`
}

function useVitals(): Vital[] {
  const { hosts, firewall, limits } = useTelemetry((state) => state.current)
  const showsFirewall = useApp((state) => state.integrations.firewall)
  const { cpu, memoryUsed, memoryTotal, hottest, power, running, guests } = summarize(hosts)
  const download = showsFirewall ? firewall?.download : null
  const upload = firewall?.upload
  const hottestHost = hosts.find(({ cpuTemperatures }) => hottest !== null && cpuTemperatures.includes(hottest))
  const hasServer = hosts.length > 0
  const vitals: (Vital | false)[] = [
    hasServer && {
      id: 'cpu',
      label: 'CPU',
      value: percent(cpu),
      figure: { kind: 'course', read: (sample) => summarize(sample.hosts).cpu, format: percent, span: 0.12 },
    },
    hasServer && {
      id: 'memory',
      label: 'Memory',
      value: percent(memoryUsed / (memoryTotal || 1)),
      note: share(memoryUsed, memoryTotal),
      figure: { kind: 'scale', ratio: memoryUsed / (memoryTotal || 1) },
    },
    hottest !== null && {
      id: 'heat',
      label: 'Hottest CPU',
      value: degrees(hottest),
      note: hosts.length > 1 && hottestHost ? titleOf(hottestHost) : `Limit ${degrees(limits.processor)}`,
      figure: { kind: 'scale', ratio: heatRatio(hottest), limit: heatRatio(limits.processor) },
    },
    hasServer && {
      id: 'guests',
      label: 'VMs & LXCs',
      value: `${running} of ${guests}`,
      note: guests > running ? `${guests - running} stopped` : 'All running',
      figure: { kind: 'seats', used: running, total: guests },
    },
    download != null && {
      id: 'download',
      label: 'Download',
      value: megabits(download),
      note: upload == null ? undefined : `↑ ${megabits(upload)}`,
      figure: { kind: 'course', read: (sample) => sample.firewall?.download ?? null, format: megabits, span: 10, fromZero: true },
    },
    power !== null && {
      id: 'power',
      label: 'Power',
      value: watts(power),
      figure: { kind: 'course', read: (sample) => summarize(sample.hosts).power, format: watts, span: 20 },
    },
  ]
  return vitals.filter((vital) => vital !== false)
}

function Tile({ label, value, note, figure, order }: Vital & { order: number }) {
  const { history, window, past: replays } = useTelemetry()
  const [picked, setPicked] = useState<number | null>(null)
  const plot = useRef<HTMLElement>(null)
  const slots = useMemo(() => (figure.kind === 'course' ? courseOf(history, window, figure.read) : []), [history, window, figure])
  const known = slots.flatMap((slot) => slot.value ?? [])
  const past = picked === null ? null : (slots[picked]?.value ?? null)
  const age = picked === null ? 0 : slotAge(slots, picked, window)

  const follow = ({ clientX, pointerType }: PointerEvent) => {
    if (!plot.current || slots.length === 0 || pointerType === 'touch') return
    const { left, right } = plot.current.getBoundingClientRect()
    const index = slots.length - 1 - Math.floor((right - clientX) / BAR_PITCH)
    setPicked(clientX >= left && clientX <= right && index >= 0 ? index : null)
  }

  const highest = figure.kind === 'course' && known.length > 0 ? `Peak ${figure.format(Math.max(...known))}` : undefined
  const when = replays ? weekday(history[history.length - 1].time - age) : age === 0 ? 'now' : `${age} s ago`
  const isPast = figure.kind === 'course' && past !== null
  return (
    <div className="vital" style={{ '--order': order } as CSSProperties} onPointerMove={follow} onPointerLeave={() => setPicked(null)}>
      <dt>{label}</dt>
      <dd>
        <Reading text={isPast ? figure.format(past) : value} />
      </dd>
      <dd className="vital-note" data-past={isPast}>
        {isPast ? when : (note ?? highest)}
      </dd>
      <dd className="vital-figure" ref={plot} aria-hidden="true">
        {figure.kind === 'course' && <Course slots={slots} span={figure.span} fromZero={figure.fromZero} picked={picked} />}
        {figure.kind === 'scale' && <Scale {...figure} />}
        {figure.kind === 'seats' && <Seats {...figure} />}
      </dd>
    </div>
  )
}

/** Alerts and the most important values next to the rack, or below it in a narrow window. */
export function Vitals() {
  const vitals = useVitals()
  const panel = useRef<HTMLElement>(null)
  useFrameEdge(panel, 'bottom')

  return (
    <section ref={panel} className="vitals glass" aria-label="Summary">
      <Alerts />
      <dl>
        {vitals.map((vital, index) => (
          <Tile key={vital.id} {...vital} order={index} />
        ))}
      </dl>
    </section>
  )
}
