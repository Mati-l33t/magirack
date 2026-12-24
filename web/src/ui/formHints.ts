/** Room between a field and its hint, and between the hint and the edge of the window, in pixels. */
const GAP = 8

function explain({ validity, validationMessage, minLength }: HTMLInputElement) {
  if (validity.valueMissing) return 'Fill this in first.'
  if (validity.tooShort) return `Use at least ${minLength} characters.`
  if (validity.typeMismatch) return 'Enter the whole address, for example https://example.com.'
  return validationMessage
}

/** Shows what is missing in a form in the style of the app, instead of the message of the browser. */
export function startFormHints() {
  const hint = document.createElement('div')
  hint.className = 'form-hint'
  hint.setAttribute('role', 'alert')
  // A popover lies above open dialogs as well.
  hint.popover = 'manual'
  let field: HTMLInputElement | null = null

  // The form can move at any time, for example together with the rack on the sign-in page.
  const follow = () => {
    if (!field) return
    const { left, bottom, top } = field.getBoundingClientRect()
    const fitsBelow = bottom + GAP + hint.offsetHeight < innerHeight
    hint.style.left = `${Math.max(GAP, Math.min(left, innerWidth - hint.offsetWidth - GAP))}px`
    hint.style.top = `${fitsBelow ? bottom + GAP : top - GAP - hint.offsetHeight}px`
    requestAnimationFrame(follow)
  }

  const hide = () => {
    field = null
    hint.remove()
  }

  // The browser reports every wrong field, the first one first.
  document.addEventListener(
    'invalid',
    (event) => {
      event.preventDefault()
      if (field || !(event.target instanceof HTMLInputElement)) return
      event.target.focus()
      field = event.target
      hint.textContent = explain(field)
      document.body.append(hint)
      hint.showPopover()
      follow()
    },
    true,
  )
  for (const type of ['input', 'focusout', 'pointerdown']) document.addEventListener(type, hide)
}
