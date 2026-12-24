import { useTelemetry } from '../state/telemetry'
import { Scale } from './Figures'
import { heatRatio } from './heat'
import { degrees } from './format'

interface MeterProps {
  label: string
  value: string
  ratio: number
  /** Ratios at which the fill turns to warning and critical. */
  limits?: [warning: number, critical: number]
  /** Marks the range above the first limit. */
  showsLimit?: boolean
}

export function Meter({ label, value, ratio, limits = [0.8, 0.92], showsLimit = false }: MeterProps) {
  const level = ratio >= limits[1] ? 'critical' : ratio >= limits[0] ? 'warning' : 'normal'
  const width = Math.min(100, Math.max(0, ratio * 100))
  return (
    <div className="meter" data-level={level}>
      <span className="meter-label">{label}</span>
      <span className="meter-value">
        {level !== 'normal' && <span className="flag">{level === 'warning' ? 'High' : 'Critical'}</span>}
        {value}
      </span>
      <div className="meter-track" role="meter" aria-label={label} aria-valuenow={Math.round(width)} aria-valuetext={value}>
        <Scale ratio={ratio} limit={showsLimit ? limits[0] : undefined} />
      </div>
    </div>
  )
}

/** Degrees above the limit at which a temperature is critical. */
const VERY_HOT = 10

export function HeatMeter({ label, temperature }: { label: string; temperature: number }) {
  const limit = useTelemetry((state) => state.current.limits.processor)
  return <Meter label={label} value={degrees(temperature)} ratio={heatRatio(temperature)} limits={[heatRatio(limit), heatRatio(limit + VERY_HOT)]} showsLimit />
}
