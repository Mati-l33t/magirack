import { FitAddon } from '@xterm/addon-fit'
import { SearchAddon } from '@xterm/addon-search'
import { WebLinksAddon } from '@xterm/addon-web-links'
import { Terminal } from '@xterm/xterm'
import type { ITheme } from '@xterm/xterm'
import '@xterm/xterm/css/xterm.css'
import { useApp } from '../../../state/app'
import type { Theme } from '../../../state/app'
import { copyText } from '../../copyText'
import type { TerminalView } from './view'

const COLORS: Record<Theme, ITheme> = {
  dark: { background: '#050505', foreground: '#e8e8e8', cursor: '#ff5f00', selectionBackground: '#ff5f0055' },
  light: { background: '#ffffff', foreground: '#161513', cursor: '#e05300', selectionBackground: '#ff5f0040' },
}
const HISTORY_LINES = 10_000

/** The server refuses bigger messages, for example when a long text is pasted. */
const MAX_MESSAGE = 16_384

const isMac = navigator.userAgent.includes('Mac')

const openLink = (_event: MouseEvent, address: string) => {
  if (/^https?:/.test(address)) window.open(address, '_blank', 'noopener,noreferrer')
}

/** What Ctrl makes of a letter. */
const withControl = (text: string) => (/^[@-_a-z]$/.test(text) ? String.fromCharCode(text.toUpperCase().charCodeAt(0) & 31) : text)

function visibleText({ buffer: { active }, rows }: Terminal) {
  const lines = Array.from({ length: rows }, (_, row) => active.getLine(active.viewportY + row)?.translateToString(true) ?? '')
  return lines.join('\n').trimEnd()
}

interface TerminalHandlers {
  /** Input in the form that a terminal sends. */
  onInput: (text: string) => void
  onFind: () => void
}

/** Terminal with everything that does not depend on the connection. */
export function createTerminal(target: HTMLElement, { onInput, onFind }: TerminalHandlers) {
  const { theme, consoleTextSize } = useApp.getState()
  const terminal = new Terminal({
    cursorBlink: true,
    fontFamily: "'Geist Mono Variable', monospace",
    fontSize: consoleTextSize,
    lineHeight: 1.25,
    linkHandler: { activate: openLink },
    scrollback: HISTORY_LINES,
    theme: COLORS[theme],
  })
  const fit = new FitAddon()
  const search = new SearchAddon()
  terminal.loadAddon(fit)
  terminal.loadAddon(search)
  terminal.loadAddon(new WebLinksAddon(openLink))
  let control = false

  const input = (text: string) => {
    onInput(control ? withControl(text) : text)
    control = false
  }
  terminal.onData(input)
  terminal.attachCustomKeyEventHandler((event) => {
    if (event.type !== 'keydown' || !event.ctrlKey || event.altKey || event.metaKey || isMac) return true
    const key = event.key.toLowerCase()
    if (key === 'c' && (event.shiftKey || terminal.hasSelection())) {
      event.preventDefault()
      copyText(terminal.getSelection())
      terminal.clearSelection()
      return false
    }
    if (key === 'f' && event.shiftKey) {
      event.preventDefault()
      onFind()
      return false
    }
    // Left to the browser, which then pastes.
    return key !== 'v'
  })

  terminal.open(target)
  fit.fit()
  terminal.focus()
  const observer = new ResizeObserver(() => fit.fit())
  observer.observe(target)
  const unsubscribe = useApp.subscribe((state, before) => {
    if (state.theme !== before.theme) terminal.options.theme = COLORS[state.theme]
    if (state.consoleTextSize === before.consoleTextSize) return
    terminal.options.fontSize = state.consoleTextSize
    fit.fit()
  })

  const view: TerminalView = {
    kind: 'terminal',
    focus: () => terminal.focus(),
    press: ({ sequence }) => {
      // Programs such as editors ask for other codes of the arrow keys.
      onInput(terminal.modes.applicationCursorKeysMode ? sequence.replace('\x1b[', '\x1bO') : sequence)
      terminal.focus()
    },
    holdControl: (held) => {
      control = held
      terminal.focus()
    },
    paste: (text) => {
      terminal.paste(text)
      terminal.focus()
    },
    text: () => terminal.getSelection() || visibleText(terminal),
    find: (text, backwards = false) => {
      if (!text) {
        terminal.clearSelection()
        return true
      }
      return backwards ? search.findPrevious(text) : search.findNext(text)
    },
    close: () => {
      unsubscribe()
      observer.disconnect()
      terminal.dispose()
    },
  }
  return { terminal, view }
}

/** Shows the text console that answers on an open connection. */
export function openTerminal(target: HTMLElement, socket: WebSocket, onFind: () => void): TerminalView {
  const encoder = new TextEncoder()
  const send = (data: Uint8Array<ArrayBuffer>) => {
    if (socket.readyState !== WebSocket.OPEN) return
    for (let start = 0; start < data.length; start += MAX_MESSAGE) socket.send(data.subarray(start, start + MAX_MESSAGE))
  }
  const { terminal, view } = createTerminal(target, { onInput: (text) => send(encoder.encode(text)), onFind })
  const sendSize = () => {
    if (socket.readyState === WebSocket.OPEN) socket.send(JSON.stringify({ columns: terminal.cols, rows: terminal.rows }))
  }
  terminal.onBinary((text) => send(Uint8Array.from(text, (character) => character.charCodeAt(0))))
  terminal.onResize(sendSize)
  socket.onmessage = ({ data }: MessageEvent<ArrayBuffer>) => terminal.write(new Uint8Array(data))
  sendSize()
  return view
}
