import type { ReactNode } from 'react'

export function Setting({ title, detail, children }: { title: string; detail: string; children: ReactNode }) {
  return (
    <div className="setting">
      <div>
        <h4>{title}</h4>
        <p>{detail}</p>
      </div>
      {children}
    </div>
  )
}
