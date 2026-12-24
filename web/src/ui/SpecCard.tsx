import type { ReactNode } from 'react'

interface SpecCardProps {
  title: string
  /** Rows without a value are left out. */
  items: [label: string, value: string | null][]
  /** Shown next to the title. */
  state?: ReactNode
  children?: ReactNode
}

/** Card with one fact per row, for example about a machine. */
export function SpecCard({ title, items, state, children }: SpecCardProps) {
  return (
    <section className="card spec">
      <header>
        <h3>{title}</h3>
        {state}
      </header>
      <dl>
        {items.map(
          ([label, value]) =>
            value && (
              <div key={label}>
                <dt>{label}</dt>
                <dd>{value}</dd>
              </div>
            ),
        )}
      </dl>
      {children}
    </section>
  )
}
