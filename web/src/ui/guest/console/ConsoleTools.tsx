import { useCallback, useEffect, useRef, useState } from 'react'
import type { KeyboardEvent, ReactNode } from 'react'
import { KEYBOARD_OPTIONS, strokeOf } from '../../../data/keyboards'
import { LARGEST_TEXT, SMALLEST_TEXT, useApp } from '../../../state/app'
import { copyText, readClipboard } from '../../copyText'
import {
  CameraIcon, CheckIcon, ChevronIcon, CloseIcon, CopyIcon, KeyboardIcon, LargerTextIcon, PasteIcon, SearchIcon, SmallerTextIcon,
} from '../../icons'
import { Select } from '../../Select'
import { useDismiss } from '../../useDismiss'
import { COMBINATIONS, EXTRA_KEYS } from './keys'
import type { ConsoleView, ScreenView, TerminalView } from './view'

const CONFIRMATION_SECONDS = 2

interface ToolProps {
  label: string
  onClick: () => void
  disabled?: boolean
  pressed?: boolean
  className?: string
  children: ReactNode
}

export function Tool({ label, onClick, disabled, pressed, className = '', children }: ToolProps) {
  return (
    <button
      type="button"
      className={`icon-button ${className}`}
      aria-label={label}
      aria-pressed={pressed}
      data-tip={label}
      disabled={disabled}
      onClick={onClick}
    >
      {children}
    </button>
  )
}

/** Copy button that confirms for a moment. */
function CopyTool({ label, text }: { label: string; text: () => string }) {
  const [copied, setCopied] = useState(false)
  useEffect(() => {
    if (!copied) return
    const timer = setTimeout(() => setCopied(false), CONFIRMATION_SECONDS * 1000)
    return () => clearTimeout(timer)
  }, [copied])
  return (
    <Tool label={copied ? 'Copied' : label} onClick={() => copyText(text()).then(() => setCopied(true))}>
      {copied ? <CheckIcon /> : <CopyIcon />}
    </Tool>
  )
}

export type Panel = 'find' | 'paste' | null

interface ToolsProps<View> {
  view: View
  panel: Panel
  onPanel: (panel: Panel) => void
}

export function TerminalTools({ view, panel, onPanel }: ToolsProps<TerminalView>) {
  const { consoleTextSize, setConsoleTextSize } = useApp()
  const paste = async () => {
    const text = await readClipboard()
    if (text === null) onPanel(panel === 'paste' ? null : 'paste')
    else view.paste(text)
  }
  return (
    <>
      <CopyTool label="Copy" text={view.text} />
      <Tool label="Paste" pressed={panel === 'paste'} onClick={paste}>
        <PasteIcon />
      </Tool>
      <Tool label="Find" pressed={panel === 'find'} onClick={() => onPanel(panel === 'find' ? null : 'find')}>
        <SearchIcon />
      </Tool>
      <Tool label="Smaller text" disabled={consoleTextSize <= SMALLEST_TEXT} onClick={() => setConsoleTextSize(consoleTextSize - 1)}>
        <SmallerTextIcon />
      </Tool>
      <Tool label="Larger text" disabled={consoleTextSize >= LARGEST_TEXT} onClick={() => setConsoleTextSize(consoleTextSize + 1)}>
        <LargerTextIcon />
      </Tool>
    </>
  )
}

function KeyMenu({ view }: { view: ScreenView }) {
  const root = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const close = useCallback(() => setOpen(false), [])
  useDismiss(open, root, close)
  return (
    <div className="key-menu" ref={root}>
      <button type="button" className="button" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
        Keys
        <ChevronIcon />
      </button>
      {open && (
        <div role="menu" aria-label="Keys">
          {COMBINATIONS.map((combination) => (
            <button
              key={combination.name}
              type="button"
              role="menuitem"
              onClick={() => {
                close()
                view.combine(combination)
              }}
            >
              {combination.name}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}

interface ScreenToolsProps extends ToolsProps<ScreenView> {
  /** Name for the file of a picture. */
  name: string
  /** Text that was copied inside the virtual machine. */
  copied: string
}

export function ScreenTools({ view, panel, onPanel, name, copied }: ScreenToolsProps) {
  const savePicture = async () => {
    const link = document.createElement('a')
    link.href = URL.createObjectURL(await view.picture())
    link.download = `${name}.png`
    link.click()
    URL.revokeObjectURL(link.href)
    view.focus()
  }
  return (
    <>
      <Tool label="Keyboard" className="touch-only" onClick={view.showKeyboard}>
        <KeyboardIcon />
      </Tool>
      {copied && <CopyTool label="Copy the text from the VM" text={() => copied} />}
      <Tool label="Paste text" pressed={panel === 'paste'} onClick={() => onPanel(panel === 'paste' ? null : 'paste')}>
        <PasteIcon />
      </Tool>
      <Tool label="Save a picture" onClick={savePicture}>
        <CameraIcon />
      </Tool>
      <KeyMenu view={view} />
    </>
  )
}

/** Closes a panel with Escape without closing the window around it. */
const onEscape = (close: () => void) => (event: KeyboardEvent) => {
  if (event.key !== 'Escape') return
  event.preventDefault()
  event.stopPropagation()
  close()
}

export function FindPanel({ view, onClose }: { view: TerminalView; onClose: () => void }) {
  const [text, setText] = useState('')
  const [found, setFound] = useState(true)
  const find = (backwards: boolean) => setFound(view.find(text, backwards))
  return (
    <form
      className="console-panel"
      onKeyDown={onEscape(onClose)}
      onSubmit={(event) => {
        event.preventDefault()
        find(false)
      }}
    >
      <div className="search">
        <SearchIcon />
        <input
          type="text"
          autoFocus
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          enterKeyHint="search"
          placeholder="Find in the console"
          aria-label="Find in the console"
          value={text}
          onChange={({ target }) => {
            setText(target.value)
            setFound(view.find(target.value, true))
          }}
        />
        {!found && <small role="status">Not found</small>}
      </div>
      <Tool label="Older match" className="upwards" onClick={() => find(true)}>
        <ChevronIcon />
      </Tool>
      <Tool label="Newer match" onClick={() => find(false)}>
        <ChevronIcon />
      </Tool>
      <Tool label="Close" onClick={onClose}>
        <CloseIcon />
      </Tool>
    </form>
  )
}

/** Takes a text to paste where the browser does not hand out the clipboard, or where it has to be typed. */
export function PastePanel({ view, onClose }: { view: ConsoleView; onClose: () => void }) {
  const { guestKeyboard, setGuestKeyboard } = useApp()
  const [text, setText] = useState('')
  const [typing, setTyping] = useState(false)
  const screen = view.kind === 'screen'
  const missing = screen ? [...new Set(text)].filter((character) => character !== '\r' && !strokeOf(character, guestKeyboard)) : []

  useEffect(() => {
    if (screen) readClipboard().then((found) => found && setText((current) => current || found))
  }, [screen])

  const submit = async () => {
    if (!screen) view.paste(text)
    else {
      setTyping(true)
      await view.type(text, guestKeyboard)
    }
    onClose()
  }
  return (
    <form
      className="console-panel paste-panel"
      onKeyDown={onEscape(onClose)}
      onSubmit={(event) => {
        event.preventDefault()
        submit()
      }}
    >
      <textarea
        autoFocus
        rows={3}
        spellCheck={false}
        autoCapitalize="off"
        readOnly={typing}
        placeholder="Paste the text here"
        aria-label="Text to paste"
        value={text}
        onChange={({ target }) => setText(target.value)}
      />
      {screen && (
        <div className="paste-keyboard">
          <Select label="Keyboard of the VM" options={KEYBOARD_OPTIONS} value={guestKeyboard} onChange={setGuestKeyboard} />
          <p>
            {missing.length > 0
              ? `This keyboard does not have ${missing.slice(0, 8).join(' ')}`
              : 'MagiRack types the text for you. If characters come out wrong, choose the keyboard that is set in the VM.'}
          </p>
        </div>
      )}
      <div className="paste-actions">
        <button type="submit" className="button primary" disabled={!text || typing}>
          {typing ? 'Typing' : screen ? 'Type it' : 'Paste'}
        </button>
        <button type="button" className="button" onClick={onClose}>
          Cancel
        </button>
      </div>
    </form>
  )
}

/** Row of keys for devices without a keyboard. */
export function TouchKeys({ view }: { view: ConsoleView }) {
  const [control, setControl] = useState(false)
  // Keeps the on-screen keyboard open.
  const keepFocus = (event: { preventDefault: () => void }) => event.preventDefault()
  return (
    <div className="console-keys" onPointerDown={keepFocus} onMouseDown={keepFocus}>
      <button
        type="button"
        aria-pressed={control}
        onClick={() => {
          view.holdControl(!control)
          setControl(!control)
        }}
      >
        Ctrl
      </button>
      {EXTRA_KEYS.map((extra) => (
        <button
          key={extra.key}
          type="button"
          aria-label={extra.name}
          onClick={() => {
            view.press(extra)
            setControl(false)
          }}
        >
          {extra.label}
        </button>
      ))}
    </div>
  )
}
