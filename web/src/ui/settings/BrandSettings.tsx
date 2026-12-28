import { useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { source } from '../../data/source'
import { useSession } from '../../state/session'
import { LONGEST_SIGN } from '../../state/signs'
import { BrandMark } from '../Brand'
import { IMAGE_TYPES } from '../editor/IconPicker'
import { UploadIcon } from '../icons'
import { Setting } from './Setting'

function BrandForm({ onDone }: { onDone: () => void }) {
  const saved = useSession((state) => state.brand)
  const [name, setName] = useState(saved.name)
  const [logo, setLogo] = useState(saved.logo)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const file = useRef<HTMLInputElement>(null)

  const run = async (work: () => Promise<void>) => {
    setBusy(true)
    setError(null)
    try {
      await work()
    } catch (problem) {
      setError((problem as Error).message)
    }
    setBusy(false)
  }

  const save = (event: FormEvent) => {
    event.preventDefault()
    void run(async () => {
      const brand = { name: name.trim(), logo }
      await source.saveBrand(brand)
      useSession.setState({ brand })
      onDone()
    })
  }

  return (
    <form className="connect-form connect-fields brand-form" onSubmit={save}>
      <label className="field">
        <span>Name</span>
        <input
          type="text"
          value={name}
          maxLength={LONGEST_SIGN}
          placeholder={logo ? 'None, only the logo' : 'MagiRack'}
          autoComplete="off"
          spellCheck={false}
          onChange={(event) => setName(event.target.value)}
        />
      </label>
      <div className="field">
        <span>Logo</span>
        <div className="brand-logo">
          <span>{logo ? <img src={source.iconUrl(logo)} alt="Your logo" /> : <BrandMark />}</span>
          <button type="button" className="button" disabled={busy} onClick={() => file.current?.click()}>
            <UploadIcon />
            Upload
          </button>
          {logo && (
            <button type="button" className="button" disabled={busy} onClick={() => setLogo('')}>
              Remove
            </button>
          )}
          <input
            ref={file}
            type="file"
            accept={IMAGE_TYPES}
            hidden
            onChange={({ target }) => {
              const image = target.files?.[0]
              if (image) void run(async () => setLogo(await source.uploadIcon(image)))
              target.value = ''
            }}
          />
        </div>
      </div>
      <button type="submit" className="button primary" disabled={busy}>
        Save
      </button>
      {error && (
        <p className="problem" role="alert">
          {error}
        </p>
      )}
    </form>
  )
}

/** The name and logo at the top of the page. The rack itself keeps those of MagiRack. */
export function BrandSettings() {
  const { name, logo } = useSession((state) => state.brand)
  const [open, setOpen] = useState(false)
  return (
    <section className="control-settings">
      <Setting title="Name and logo" detail={name || logo ? 'Your own, at the top left. Leave both empty for MagiRack.' : 'Show your own at the top left instead of MagiRack.'}>
        <button type="button" className="button" aria-expanded={open} onClick={() => setOpen(!open)}>
          {open ? 'Cancel' : 'Change'}
        </button>
      </Setting>
      {open && <BrandForm onDone={() => setOpen(false)} />}
    </section>
  )
}
