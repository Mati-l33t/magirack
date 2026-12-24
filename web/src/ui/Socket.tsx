import type { SwitchPort } from '../data/types'

/** Socket as seen from the front, with the plug of a connected cable. */
export function Socket({ kind, linked }: { kind: SwitchPort['kind']; linked: boolean }) {
  const fiber = kind === 'fiber'
  return (
    <svg className="socket" viewBox="0 0 34 26" aria-hidden="true">
      <path className="socket-hole" d={fiber ? 'M3 6h28v14H3Z' : 'M3 3h28v15h-6v3h-4v3h-8v-3H9v-3H3Z'} />
      {linked && <path className="socket-plug" d={fiber ? 'M7 9h20v8H7Z' : 'M6.5 6h21v9.5h-5v3h-3.5V21h-4v-2.5H11.5v-3h-5Z'} />}
      {!fiber && <path className="socket-pins" d="M10 3v3.5M13 3v3.5M16 3v3.5M19 3v3.5M22 3v3.5M25 3v3.5" />}
    </svg>
  )
}
