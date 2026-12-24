import RFB from '@novnc/novnc'
import { strokeOf } from '../../../data/keyboards'
import type { KeyboardId } from '../../../data/keyboards'
import { useApp } from '../../../state/app'
import { KEY_SYMBOLS } from './keys'
import type { KeyName } from './keys'
import type { ScreenView } from './view'

/** The virtual machine handles one key event in this time, and drops them when too many wait. */
const EVENT_MILLISECONDS = 11

/** Number of a character in the VNC protocol. */
function symbolOf(character: string) {
  if (character === '\n') return KEY_SYMBOLS.Enter
  if (character === '\t') return KEY_SYMBOLS.Tab
  const code = character.codePointAt(0) ?? 0
  return code >= 0x20 && code <= 0xff ? code : 0x01000000 | code
}

const wait = (milliseconds: number) => new Promise((resolve) => setTimeout(resolve, milliseconds))

/** Kept in the hidden field, so that there is always something to delete. */
const FILLER = '_'.repeat(32)

interface KeyboardHandlers {
  onDelete: () => void
  onCharacter: (character: string) => void
}

/** On-screen keyboards only write into text fields, so what they write is passed on as keys. */
function createKeyboard(target: HTMLElement, { onDelete, onCharacter }: KeyboardHandlers) {
  const field = document.createElement('textarea')
  field.className = 'screen-keyboard'
  field.setAttribute('aria-label', 'Keyboard input')
  Object.assign(field, { autocomplete: 'off', autocapitalize: 'off', spellcheck: false, tabIndex: -1, value: FILLER })
  let before = FILLER
  field.addEventListener('input', () => {
    const { value } = field
    let same = 0
    while (same < before.length && before[same] === value[same]) same++
    for (let index = same; index < before.length; index++) onDelete()
    for (const character of value.slice(same)) onCharacter(character)
    before = value
    if (value.length < FILLER.length / 2 || value.length > FILLER.length * 4) field.value = before = FILLER
  })
  target.append(field)
  return field
}

export interface ScreenEvents {
  onReady: () => void
  onRefused: () => void
  /** Text was copied inside the virtual machine. Only some are set up to tell. */
  onCopied: (text: string) => void
}

/** Shows the screen of a virtual machine that answers on an open connection. */
export function openScreen(target: HTMLElement, socket: WebSocket, password: string, events: ScreenEvents): ScreenView {
  const screen = new RFB(target, socket, { credentials: { password } })
  screen.scaleViewport = true
  screen.background = 'transparent'
  screen.showDotCursor = true
  let control = false
  let closed = false

  /** Presses keys together, the last one in the middle. */
  const press = (keys: { symbol: number; code: string }[]) => {
    const held = control ? [{ symbol: KEY_SYMBOLS.ControlLeft, code: 'ControlLeft' }, ...keys] : keys
    for (const { symbol, code } of held) screen.sendKey(symbol, code, true)
    for (const { symbol, code } of held.toReversed()) screen.sendKey(symbol, code, false)
    control = false
    return held.length * 2
  }
  const named = (name: KeyName) => ({ symbol: KEY_SYMBOLS[name], code: name })

  /** Returns the number of key events. */
  const typeCharacter = (character: string, keyboard: KeyboardId) => {
    const stroke = strokeOf(character, keyboard)
    if (!stroke) return press([{ symbol: symbolOf(character), code: '' }])
    const key = { symbol: symbolOf(character), code: stroke.key }
    const events = press(stroke.modifier ? [named(stroke.modifier), key] : [key])
    return stroke.waiting ? events + press([named('Space')]) : events
  }

  const keyboard = createKeyboard(target, {
    onDelete: () => press([named('Backspace')]),
    onCharacter: (character) => typeCharacter(character, useApp.getState().guestKeyboard),
  })
  screen.addEventListener('connect', () => {
    screen.focus()
    events.onReady()
  })
  screen.addEventListener('securityfailure', events.onRefused)
  screen.addEventListener('clipboard', ({ detail }) => events.onCopied(detail.text))

  return {
    kind: 'screen',
    focus: () => screen.focus(),
    press: ({ key }) => press([named(key)]),
    holdControl: (held) => {
      control = held
    },
    type: async (text, layout) => {
      for (const character of text.replace(/\r\n?/g, '\n')) {
        if (closed) return
        await wait(typeCharacter(character, layout) * EVENT_MILLISECONDS)
      }
    },
    combine: ({ keys }) => {
      press(keys.map(named))
      screen.focus()
    },
    showKeyboard: () => keyboard.focus(),
    picture: () => new Promise((resolve) => screen.toBlob(resolve, 'image/png')),
    close: () => {
      closed = true
      screen.disconnect()
      keyboard.remove()
    },
  }
}
