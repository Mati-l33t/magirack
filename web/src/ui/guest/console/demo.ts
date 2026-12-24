import { runDemoCommand } from '../../../data/demoShell'
import { findGuest } from '../../../state/hosts'
import { useTelemetry } from '../../../state/telemetry'
import { createTerminal } from './terminal'

/** Terminal for the demo that knows a few commands. */
export function openDemoTerminal(target: HTMLElement, key: string, onFind: () => void) {
  const guest = () => findGuest(useTelemetry.getState().current, key)
  let line = ''
  const type = (text: string) => {
    if (text.startsWith('\x1b')) return
    for (const character of text) {
      if (character === '\r') {
        terminal.writeln('')
        const current = guest()
        if (line.trim() === 'clear') terminal.clear()
        else if (current) for (const row of runDemoCommand(line, current)) terminal.writeln(row)
        line = ''
        prompt()
      } else if (character === '\x7f') {
        if (line) terminal.write('\b \b')
        line = line.slice(0, -1)
      } else if (character === '\x03') {
        terminal.writeln('^C')
        line = ''
        prompt()
      } else if (character >= ' ') {
        line += character
        terminal.write(character)
      }
    }
  }
  const { terminal, view } = createTerminal(target, { onInput: type, onFind })
  const prompt = () => terminal.write(`root@${guest()?.name}:~# `)
  terminal.writeln('Demo console. Type help for a few commands to try.')
  prompt()
  return view
}
