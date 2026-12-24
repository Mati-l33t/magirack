/**
 * A virtual machine only receives which keys are pressed, and its own keyboard
 * setting decides what they mean. To type a text, its layout has to be known.
 */
export type KeyboardId = 'us' | 'uk' | 'nordic' | 'german'

interface Keyboard {
  name: string
  /** Characters in the order of KEYS. */
  plain: string
  shift: string
  altGr: Record<string, string>
  /** Accents that wait for the next key. */
  waiting: string
}

const KEYS = [
  'Backquote', ...Array.from('1234567890', (digit) => `Digit${digit}`), 'Minus', 'Equal',
  ...Array.from('QWERTYUIOP', (letter) => `Key${letter}`), 'BracketLeft', 'BracketRight',
  ...Array.from('ASDFGHJKL', (letter) => `Key${letter}`), 'Semicolon', 'Quote', 'Backslash',
  'IntlBackslash', ...Array.from('ZXCVBNM', (letter) => `Key${letter}`), 'Comma', 'Period', 'Slash',
]

const KEYBOARDS: Record<KeyboardId, Keyboard> = {
  us: {
    name: 'US English',
    plain: "`1234567890-=qwertyuiop[]asdfghjkl;'\\\\zxcvbnm,./",
    shift: '~!@#$%^&*()_+QWERTYUIOP{}ASDFGHJKL:"||ZXCVBNM<>?',
    altGr: {},
    waiting: '',
  },
  uk: {
    name: 'UK English',
    plain: "`1234567890-=qwertyuiop[]asdfghjkl;'#\\zxcvbnm,./",
    shift: '¬!"£$%^&*()_+QWERTYUIOP{}ASDFGHJKL:@~|ZXCVBNM<>?',
    altGr: { '€': 'Digit4' },
    waiting: '',
  },
  nordic: {
    name: 'Finnish, Swedish',
    plain: "§1234567890+´qwertyuiopå¨asdfghjklöä'<zxcvbnm,.-",
    shift: '½!"#¤%&/()=?`QWERTYUIOPÅ^ASDFGHJKLÖÄ*>ZXCVBNM;:_',
    altGr: {
      '@': 'Digit2', '£': 'Digit3', $: 'Digit4', '€': 'KeyE', '{': 'Digit7', '[': 'Digit8', ']': 'Digit9', '}': 'Digit0',
      '\\': 'Minus', '~': 'BracketRight', '|': 'IntlBackslash',
    },
    waiting: '´`¨^~',
  },
  german: {
    name: 'German',
    plain: '^1234567890ß´qwertzuiopü+asdfghjklöä#<yxcvbnm,.-',
    shift: "°!\"§$%&/()=?`QWERTZUIOPÜ*ASDFGHJKLÖÄ'>YXCVBNM;:_",
    altGr: {
      '{': 'Digit7', '[': 'Digit8', ']': 'Digit9', '}': 'Digit0', '\\': 'Minus', '@': 'KeyQ', '€': 'KeyE', '~': 'BracketRight',
      '|': 'IntlBackslash',
    },
    waiting: '^´`',
  },
}

export const KEYBOARD_OPTIONS = (Object.keys(KEYBOARDS) as KeyboardId[]).map((id) => ({ id, name: KEYBOARDS[id].name }))

export function usualKeyboard(): KeyboardId {
  const language = navigator.language.toLowerCase()
  if (/^(fi|sv)/.test(language)) return 'nordic'
  if (language.startsWith('de')) return 'german'
  return language === 'en-gb' ? 'uk' : 'us'
}

export interface Stroke {
  key: string
  modifier?: 'ShiftLeft' | 'AltRight'
  /** Needs a space to appear by itself. */
  waiting: boolean
}

const OTHER_KEYS: Record<string, string> = { ' ': 'Space', '\n': 'Enter', '\t': 'Tab' }

/** How to type a character, or null when the keyboard does not have it. */
export function strokeOf(character: string, id: KeyboardId): Stroke | null {
  const { plain, shift, altGr, waiting } = KEYBOARDS[id]
  const stroke = (key: string, modifier?: Stroke['modifier']) => ({ key, modifier, waiting: waiting.includes(character) })
  if (character in OTHER_KEYS) return stroke(OTHER_KEYS[character])
  if (plain.includes(character)) return stroke(KEYS[plain.indexOf(character)])
  if (shift.includes(character)) return stroke(KEYS[shift.indexOf(character)], 'ShiftLeft')
  if (character in altGr) return stroke(altGr[character], 'AltRight')
  return null
}
