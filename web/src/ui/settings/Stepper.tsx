interface StepperProps {
  label: string
  value: number
  unit: string
  min: number
  max: number
  step: number
  onChange: (value: number) => void
}

/** A number with a button at each side. */
export function Stepper({ label, value, unit, min, max, step, onChange }: StepperProps) {
  const button = (sign: string, name: string, next: number) => (
    <button type="button" aria-label={`${label}: ${name}`} disabled={next < min || next > max} onClick={() => onChange(next)}>
      {sign}
    </button>
  )
  return (
    <div className="stepper" role="group" aria-label={label}>
      {button('−', 'lower', value - step)}
      <output>
        {value}
        {unit}
      </output>
      {button('+', 'higher', value + step)}
    </div>
  )
}
