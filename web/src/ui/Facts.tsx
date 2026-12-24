/** Leaves out facts without a value. */
export function Facts({ items }: { items: [label: string, value: string | null][] }) {
  return (
    <dl className="facts">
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
  )
}
