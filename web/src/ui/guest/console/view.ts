import type { KeyboardId } from '../../../data/keyboards'
import type { Combination, ExtraKey } from './keys'

interface CommonView {
  focus: () => void
  press: (key: ExtraKey) => void
  /** Holds Ctrl for the next key. */
  holdControl: (held: boolean) => void
  close: () => void
}

/** Text console that is connected to a guest. */
export interface TerminalView extends CommonView {
  kind: 'terminal'
  paste: (text: string) => void
  /** The selected text, or everything that is visible. */
  text: () => string
  /** Returns whether the text was found. */
  find: (text: string, backwards?: boolean) => boolean
}

/** Screen of a virtual machine. */
export interface ScreenView extends CommonView {
  kind: 'screen'
  /** Types a text key by key. */
  type: (text: string, keyboard: KeyboardId) => Promise<void>
  combine: (combination: Combination) => void
  showKeyboard: () => void
  picture: () => Promise<Blob>
}

export type ConsoleView = TerminalView | ScreenView

/** First message from the server. After it, the connection belongs to the view. */
export interface Greeting {
  /** False for the screen of a virtual machine. */
  terminal: boolean
  password?: string
  error?: string
}
