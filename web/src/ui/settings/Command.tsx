import { CheckIcon, CopyIcon } from '../icons'
import { useCopy } from '../useCopy'

/** Commands to paste in a terminal. */
export function Command({ children }: { children: string }) {
  const { copied, copy } = useCopy(children)
  return (
    <div className="command">
      <pre tabIndex={0}>
        {children}
      </pre>
      <button type="button" className="button" onClick={copy}>
        {copied ? <CheckIcon /> : <CopyIcon />}
        {copied ? 'Copied' : 'Copy'}
      </button>
    </div>
  )
}
