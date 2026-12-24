/** Numbers of keys in the VNC protocol, by their name on a keyboard. */
export const KEY_SYMBOLS = {
  ControlLeft: 0xffe3,
  ShiftLeft: 0xffe1,
  AltLeft: 0xffe9,
  AltRight: 0xfe03,
  MetaLeft: 0xffeb,
  Backspace: 0xff08,
  Tab: 0xff09,
  Enter: 0xff0d,
  Escape: 0xff1b,
  Delete: 0xffff,
  Space: 0x20,
  ArrowLeft: 0xff51,
  ArrowUp: 0xff52,
  ArrowRight: 0xff53,
  ArrowDown: 0xff54,
  F1: 0xffbe,
  F2: 0xffbf,
  F4: 0xffc1,
}
export type KeyName = keyof typeof KEY_SYMBOLS

/** Key that the on-screen keyboard of a phone or tablet does not have. */
export interface ExtraKey {
  key: KeyName
  name: string
  label: string
  /** What a terminal sends. */
  sequence: string
}

export const EXTRA_KEYS: ExtraKey[] = [
  { key: 'Escape', name: 'Escape', label: 'Esc', sequence: '\x1b' },
  { key: 'Tab', name: 'Tab', label: 'Tab', sequence: '\t' },
  { key: 'ArrowLeft', name: 'Left arrow', label: '←', sequence: '\x1b[D' },
  { key: 'ArrowUp', name: 'Up arrow', label: '↑', sequence: '\x1b[A' },
  { key: 'ArrowDown', name: 'Down arrow', label: '↓', sequence: '\x1b[B' },
  { key: 'ArrowRight', name: 'Right arrow', label: '→', sequence: '\x1b[C' },
]

export interface Combination {
  name: string
  keys: KeyName[]
}

/** Keys that the computer of the user keeps for itself. */
export const COMBINATIONS: Combination[] = [
  { name: 'Ctrl+Alt+Del', keys: ['ControlLeft', 'AltLeft', 'Delete'] },
  { name: 'Windows key', keys: ['MetaLeft'] },
  { name: 'Alt+Tab', keys: ['AltLeft', 'Tab'] },
  { name: 'Alt+F4', keys: ['AltLeft', 'F4'] },
  { name: 'Ctrl+Shift+Esc', keys: ['ControlLeft', 'ShiftLeft', 'Escape'] },
  { name: 'Ctrl+Alt+F1', keys: ['ControlLeft', 'AltLeft', 'F1'] },
  { name: 'Ctrl+Alt+F2', keys: ['ControlLeft', 'AltLeft', 'F2'] },
]
