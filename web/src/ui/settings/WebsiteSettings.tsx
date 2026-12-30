import { useState } from 'react'
import type { FormEvent } from 'react'
import { source } from '../../data/source'
import type { SavedWebsite } from '../../data/types'
import { useTelemetry } from '../../state/telemetry'
import { useRequest } from '../../state/useRequest'
import { appsOf, iconOf, isSameSite, linksOf } from '../../state/websites'
import { AppIcon } from '../AppIcon'
import { IconPicker } from '../editor/IconPicker'

const LONGEST_NAME = 40
/** The other app links are one click further. */
const FIRST_APPS = 6

/** Runs a change, then loads the list again. */
function useChange(onDone: () => void) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const run = async (change: () => Promise<void>) => {
    setBusy(true)
    setError(null)
    try {
      await change()
      onDone()
    } catch (problem) {
      setError((problem as Error).message)
    }
    setBusy(false)
  }
  return { busy, error, run }
}

/** What to search for first: "jellyfin" for jellyfin.example.com, and nothing for an IP address. */
function firstWord(address: string) {
  const host = address.replace(/^https?:\/\//i, '').split(/[/:]/)[0]
  return /^[\d.[]*$/.test(host) ? '' : host.replace(/^www\./i, '').split('.')[0]
}

interface WebsiteFormProps {
  website?: SavedWebsite
  button: string
  onSave: (name: string, address: string, icon: string) => Promise<void>
  onRemove?: () => Promise<void>
  onDone: () => void
}

function WebsiteForm({ website, button, onSave, onRemove, onDone }: WebsiteFormProps) {
  const { busy, error, run } = useChange(onDone)
  const [icon, setIcon] = useState(website?.icon ?? '')
  /** The text to search for while the owner chooses an icon. */
  const [picking, setPicking] = useState<string | null>(null)
  const usualIcon = useTelemetry(({ current }) => (website ? iconOf({ siteIcon: website.siteIcon }, website.url, linksOf(current)) : ''))
  const pick = (form: HTMLFormElement | null) => {
    const values = new FormData(form ?? undefined)
    setPicking(picking === null ? String(values.get('name')) || firstWord(String(values.get('address'))) : null)
  }
  const choose = (chosen: string) => {
    setIcon(chosen)
    setPicking(null)
  }
  const save = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const form = event.currentTarget
    const values = new FormData(form)
    void run(async () => {
      await onSave(String(values.get('name')), String(values.get('address')), icon)
      form.reset()
      choose('')
    })
  }
  return (
    <>
      <form className="connect-form connect-fields" onSubmit={save}>
        <label className="field">
          <span>Address</span>
          <input
            type="text"
            name="address"
            className="mono"
            inputMode="url"
            required
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            placeholder="https://cloud.example.com"
            defaultValue={website?.url}
          />
        </label>
        <div className="website-name">
          <button
            type="button"
            className="icon-choice"
            aria-label="Choose an icon"
            aria-expanded={picking !== null}
            data-tip="Choose icon"
            onClick={(event) => pick(event.currentTarget.form)}
          >
            <AppIcon icon={icon || usualIcon} />
          </button>
          <label className="field">
            <span>Name</span>
            <input type="text" name="name" maxLength={LONGEST_NAME} autoComplete="off" placeholder="The same as the address" defaultValue={website?.name} />
          </label>
        </div>
        {picking === null ? (
          <p className="field-wide note">{icon ? 'This is the icon that you chose.' : 'The icon comes from the website.'} Click it to choose or upload another one.</p>
        ) : (
          <div className="field-wide">
            <IconPicker name={picking} selected={icon || usualIcon} onSelect={choose}>
              {icon && (
                <button type="button" className="button" onClick={() => choose('')}>
                  Use the website's icon
                </button>
              )}
            </IconPicker>
          </div>
        )}
        <button type="submit" className="button primary" disabled={busy}>
          {busy ? 'Checking' : button}
        </button>
        {onRemove && (
          <button type="button" className="button danger" disabled={busy} onClick={() => run(onRemove)}>
            Remove
          </button>
        )}
      </form>
      {error && (
        <p className="problem" role="alert">
          {error}
        </p>
      )}
    </>
  )
}

/** Links that the owner has already added somewhere else. */
function KnownApps({ websites, onDone }: { websites: SavedWebsite[]; onDone: () => void }) {
  const current = useTelemetry((state) => state.current)
  const { busy, error, run } = useChange(onDone)
  const [all, setAll] = useState(false)
  const apps = appsOf(current).filter(({ url }) => !websites.some((website) => isSameSite(website.url, url)))
  if (apps.length === 0) return null
  const shown = all ? apps : apps.slice(0, FIRST_APPS)
  return (
    <section>
      <h4>Your app links</h4>
      <ul className="known-apps">
        {shown.map(({ name, url, icon }) => (
          <li key={url}>
            <button type="button" className="button" disabled={busy} aria-label={`Watch ${name}`} data-tip={url} onClick={() => run(() => source.addWebsite(name, url, ''))}>
              <AppIcon icon={icon} />
              {name}
            </button>
          </li>
        ))}
        {apps.length > shown.length && (
          <li>
            <button type="button" className="button" onClick={() => setAll(true)}>
              {apps.length - shown.length} more
            </button>
          </li>
        )}
      </ul>
      {error && (
        <p className="problem" role="alert">
          {error}
        </p>
      )}
    </section>
  )
}

function WatchedSite({ website, onDone }: { website: SavedWebsite; onDone: () => void }) {
  const state = useTelemetry(({ current }) => current.websites.find(({ id }) => id === website.id))
  const icon = useTelemetry(({ current }) => iconOf(website, website.url, linksOf(current)))
  const [open, setOpen] = useState(false)
  const { id, name, url } = website
  const untrusted = state?.certificate?.trusted === false
  return (
    <li>
      <div className="setting">
        <AppIcon icon={icon} />
        <div>
          <h4>
            <span className="status" data-status={state?.problem ? 'failed' : state?.delay == null ? 'unknown' : (state.certificate?.health ?? 'ok')}>
              {name}
            </span>
          </h4>
          <p>{state?.problem ? `${state.problem.title}. ${url}` : url}</p>
          {untrusted && <p>Browsers do not accept its certificate any more. If the new one is yours, press Change and save.</p>}
        </div>
        <button type="button" className="button" aria-expanded={open} aria-label={open ? undefined : `Change ${name}`} onClick={() => setOpen(!open)}>
          {open ? 'Cancel' : 'Change'}
        </button>
      </div>
      {open && (
        <WebsiteForm
          website={website}
          button="Save"
          onSave={(newName, address, newIcon) => source.changeWebsite(id, newName, address, newIcon)}
          onRemove={() => source.removeWebsite(id)}
          onDone={() => {
            setOpen(false)
            onDone()
          }}
        />
      )}
    </li>
  )
}

/** The pages that MagiRack opens every minute. */
export function WebsiteSettings() {
  const [version, setVersion] = useState(0)
  const { data, error } = useRequest(`websites ${version}`, source.websites)
  // The list stays while it loads again.
  const [websites, setWebsites] = useState<SavedWebsite[] | null>(null)
  if (data && data !== websites) setWebsites(data)
  const reload = () => setVersion((count) => count + 1)
  if (!websites) return <p className="empty">{error ?? 'Loading'}</p>
  return (
    <>
      <p className="lead">MagiRack opens each page once a minute. You get an alert when it does not work, or when its certificate is about to run out.</p>
      <section className="card stack">
        <WebsiteForm button="Watch" onSave={source.addWebsite} onDone={reload} />
        <KnownApps websites={websites} onDone={reload} />
      </section>
      {websites.length > 0 && (
        <ul className="watched-sites" aria-label="Watched pages">
          {websites.map((website) => (
            <WatchedSite key={website.id} website={website} onDone={reload} />
          ))}
        </ul>
      )}
    </>
  )
}
