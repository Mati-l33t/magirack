import { useId } from 'react'

export interface Choice<T> {
  id: T
  name: string
}

interface SegmentsProps<T> {
  label: string
  options: Choice<T>[]
  value: T
  onChange: (value: T) => void
}

export function Segments<T extends string>({ label, options, value, onChange }: SegmentsProps<T>) {
  const name = useId()
  return (
    <div className="segments" role="radiogroup" aria-label={label}>
      {options.map((option) => (
        <label key={option.id}>
          <input type="radio" name={name} checked={value === option.id} onChange={() => onChange(option.id)} />
          <span>{option.name}</span>
        </label>
      ))}
    </div>
  )
}
