import { useCallback, useId, useRef, useState } from 'react'
import type { KeyboardEvent } from 'react'
import { CheckIcon, ChevronIcon } from './icons'
import { useDismiss } from './useDismiss'

interface SelectProps<Value extends string> {
  label: string
  options: { id: Value; name: string }[]
  value: Value
  onChange: (value: Value) => void
}

export function Select<Value extends string>({ label, options, value, onChange }: SelectProps<Value>) {
  const id = useId()
  const root = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(0)
  const close = useCallback(() => setOpen(false), [])
  useDismiss(open, root, close)

  const selected = options.findIndex((option) => option.id === value)
  const show = () => {
    setActive(selected)
    setOpen(true)
  }
  const choose = (index: number) => {
    onChange(options[index].id)
    close()
  }

  const handleKey = (event: KeyboardEvent) => {
    const { key } = event
    if (event.ctrlKey || event.metaKey || event.altKey) return
    if (key === 'Tab') {
      close()
      return
    }
    const last = options.length - 1
    const moves: Record<string, number> = {
      ArrowDown: Math.min(active + 1, last),
      ArrowUp: Math.max(active - 1, 0),
      Home: 0,
      End: last,
    }
    if (key === 'Enter' || key === ' ') {
      event.preventDefault()
      if (open) choose(active)
      else show()
    } else if (key in moves) {
      event.preventDefault()
      if (open) setActive(moves[key])
      else show()
    } else if (key.length === 1) {
      const match = options.findIndex(({ name }) => name.toLowerCase().startsWith(key.toLowerCase()))
      if (match < 0) return
      setOpen(true)
      setActive(match)
    }
  }

  return (
    <div className="select" ref={root}>
      <span id={`${id}-label`}>{label}</span>
      <div className="select-field">
        <button
          type="button"
          role="combobox"
          aria-haspopup="listbox"
          aria-expanded={open}
          aria-controls={`${id}-list`}
          aria-labelledby={`${id}-label`}
          aria-activedescendant={open ? `${id}-${options[active].id}` : undefined}
          onClick={() => (open ? close() : show())}
          onKeyDown={handleKey}
        >
          {options[selected].name}
          <ChevronIcon />
        </button>
        {open && (
          <ul id={`${id}-list`} role="listbox" aria-labelledby={`${id}-label`}>
            {options.map((option, index) => (
              <li
                key={option.id}
                id={`${id}-${option.id}`}
                role="option"
                aria-selected={index === selected}
                data-active={index === active}
                onPointerMove={() => setActive(index)}
                // Keeps the keyboard focus on the button.
                onPointerDown={(event) => event.preventDefault()}
                onClick={() => choose(index)}
              >
                {option.name}
                {index === selected && <CheckIcon />}
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  )
}
