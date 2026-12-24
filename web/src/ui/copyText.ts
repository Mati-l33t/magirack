/** Puts a text in the clipboard. */
export async function copyText(text: string) {
  // This only exists on HTTPS pages, and the browser can refuse it. The older way below works everywhere.
  const copied = await navigator.clipboard?.writeText(text).then(
    () => true,
    () => false,
  )
  if (copied) return
  const before = document.activeElement
  const field = document.createElement('textarea')
  field.value = text
  field.readOnly = true
  field.className = 'visually-hidden'
  // Outside of an open dialog nothing can be selected.
  ;(document.querySelector('dialog[open]') ?? document.body).append(field)
  field.select()
  document.execCommand('copy')
  field.remove()
  if (before instanceof HTMLElement) before.focus()
}

/** Text from the clipboard, or null when the browser keeps it from the page. */
export async function readClipboard() {
  if (!navigator.clipboard?.readText) return null
  return navigator.clipboard.readText().catch(() => null)
}
