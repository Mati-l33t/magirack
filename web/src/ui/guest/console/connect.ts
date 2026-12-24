import { isDemo, source } from '../../../data/source'
import type { Guest } from '../../../data/types'
import { openDemoTerminal } from './demo'
import { openTerminal } from './terminal'
import type { ConsoleView, Greeting } from './view'

/** After this time without output, a hint appears. */
const QUIET_SECONDS = 2

export type ConsoleState =
  | { phase: 'opening' }
  | { phase: 'open'; quiet?: boolean }
  /** Ended by the guest, or never opened when there is an error. */
  | { phase: 'closed'; error?: string }

export interface ConsoleHandlers {
  onState: (state: ConsoleState) => void
  onView: (view: ConsoleView) => void
  /** The shortcut for searching was pressed. */
  onFind: () => void
  onCopied: (text: string) => void
}

/** Opens the console of a guest and returns a function that leaves it. */
export function connect({ key, kind }: Guest, target: HTMLElement, { onState, onView, onFind, onCopied }: ConsoleHandlers) {
  if (isDemo) {
    const demo = openDemoTerminal(target, key, onFind)
    onView(demo)
    onState({ phase: 'open' })
    return demo.close
  }

  let socket: WebSocket | undefined
  let view: ConsoleView | undefined
  let hint: ReturnType<typeof setTimeout> | undefined
  /** Set when the guest ends the connection, or when the user leaves. */
  let over = false

  const report = (state: ConsoleState) => {
    if (!over) onState(state)
  }
  const end = (error?: string) => {
    clearTimeout(hint)
    report({ phase: 'closed', error })
    over = true
  }
  const greet = (connection: WebSocket, { terminal, password = '', error }: Greeting, screens: typeof import('./screen') | null) => {
    if (error) return end(error)
    if (terminal) {
      view = openTerminal(target, connection, onFind)
      report({ phase: 'open' })
      hint = setTimeout(() => report({ phase: 'open', quiet: true }), QUIET_SECONDS * 1000)
      const speak = () => {
        clearTimeout(hint)
        report({ phase: 'open' })
      }
      connection.addEventListener('message', speak, { once: true })
    } else if (screens) {
      view = screens.openScreen(target, connection, password, {
        onReady: () => report({ phase: 'open' }),
        onRefused: () => end('The virtual machine refused the connection.'),
        onCopied,
      })
    }
    if (view) onView(view)
  }
  const start = async () => {
    // Loaded before connecting, because a screen starts to talk at once.
    const screens = kind === 'vm' ? await import('./screen') : null
    if (over) return
    const connection = source.openConsole(key)
    socket = connection
    connection.binaryType = 'arraybuffer'
    connection.addEventListener('close', ({ code }) => end(code === 1000 ? undefined : 'The connection was lost.'))
    connection.onmessage = ({ data }: MessageEvent<string>) => greet(connection, JSON.parse(data) as Greeting, screens)
  }
  start().catch(() => end('The console could not be loaded.'))

  return () => {
    over = true
    clearTimeout(hint)
    view?.close()
    socket?.close()
  }
}
