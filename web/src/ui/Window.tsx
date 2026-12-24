import { useLayoutEffect, useRef } from 'react'
import type { MouseEvent, ReactNode } from 'react'

interface WindowProps {
  /** ID of the heading, which gets the focus. */
  labelledBy: string
  compact?: boolean
  onClose: () => void
  /** Called for the Escape key instead of closing. */
  onCancel?: () => void
  /** Keeps a click next to the window from closing it. */
  sticky?: boolean
  children: ReactNode
}

/** Popup in front of the page. */
export function Window({ labelledBy, compact = false, onClose, onCancel = onClose, sticky = false, children }: WindowProps) {
  const dialog = useRef<HTMLDialogElement>(null)

  // A layout effect closes the dialog while it is still in the page, which returns focus to the card.
  useLayoutEffect(() => {
    const element = dialog.current
    element?.showModal()
    element?.querySelector<HTMLElement>(`#${labelledBy}`)?.focus()
    return () => element?.close()
  }, [labelledBy])

  const closeOnBackdrop = (event: MouseEvent) => {
    if (event.target === dialog.current && !sticky) onClose()
  }
  return (
    <dialog
      ref={dialog}
      className="guest-window"
      data-compact={compact}
      aria-labelledby={labelledBy}
      onPointerDown={closeOnBackdrop}
      onCancel={(event) => {
        event.preventDefault()
        onCancel()
      }}
    >
      <div className="guest-window-body">{children}</div>
    </dialog>
  )
}
