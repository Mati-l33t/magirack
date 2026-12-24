import { useState } from 'react'
import type { FormEvent } from 'react'
import { source } from '../../data/source'
import type { App, Profile } from '../../data/types'
import { AppIcon } from '../AppIcon'
import { CloseIcon, PlusIcon } from '../icons'
import { IconPicker } from './IconPicker'

interface Row extends App {
  /** Stays the same while apps are added and removed. */
  key: number
  /** Added just now. */
  fresh?: boolean
}

interface ProfileEditorProps {
  /** Name without the one of the owner. */
  usualName: string
  /** Where that name comes from, for example "Proxmox". */
  keeper: string
  profile: Profile
  /** Lets the owner choose an icon. This one is shown until then. */
  usualIcon?: string
  /** Picture when there is no icon at all. */
  fallback?: 'app' | 'container' | 'machine'
  /** First guess for the next app. */
  suggest: (count: number) => App
  /** Shown while there are no apps. */
  hint?: string
  save: (profile: Profile) => Promise<void>
  onDone: () => void
}

/** Turns "jellyfin.example.com" into a link. A name without a domain and an IP address rarely have a certificate. */
function complete(link: string) {
  const text = link.trim()
  if (!text || /^[a-z][a-z\d+.-]*:\/\//i.test(text)) return text
  const host = text.split(/[/:]/)[0]
  return `${!host.includes('.') || /^[\d.]+$/.test(host) ? 'http' : 'https'}://${text}`
}

const simplify = (text: string) => text.toLowerCase().replace(/[^\p{L}\p{N}]/gu, '')

/** Lets the owner choose the name, the icon and the links of a guest or container. */
export function ProfileEditor({ usualName, keeper, profile, usualIcon, fallback, suggest, hint, save, onDone }: ProfileEditorProps) {
  const [name, setName] = useState(profile.name)
  const [ownIcon, setOwnIcon] = useState(profile.icon ?? '')
  const [apps, setApps] = useState<Row[]>(() => profile.apps.map((app, key) => ({ ...app, key })))
  const [nextKey, setNextKey] = useState(profile.apps.length)
  const [picking, setPicking] = useState<number | 'own' | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const change = (key: number, part: Partial<App>) =>
    setApps((rows) => rows.map((row) => (row.key === key ? { ...row, ...part } : row)))

  const add = () => {
    setApps([...apps, { ...suggest(apps.length), key: nextKey, fresh: true }])
    setNextKey(nextKey + 1)
  }

  /** An app with a well-known name gets its icon without searching for it. */
  const findIcon = async ({ key, name: appName, icon }: Row) => {
    if (icon || !appName.trim()) return
    const [best] = await source.searchIcons(appName).catch(() => [])
    if (best && simplify(best.name) === simplify(appName)) {
      setApps((rows) => rows.map((row) => (row.key === key && !row.icon ? { ...row, icon: best.id } : row)))
    }
  }

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const custom = name.trim() === usualName ? '' : name.trim()
      const links = apps.map(({ name: app, url, icon }) => ({ name: app, url: complete(url), icon }))
      await save({ name: custom, icon: ownIcon, apps: links })
      onDone()
    } catch (problem) {
      setError((problem as Error).message)
      setBusy(false)
    }
  }

  return (
    <form className="editor" onSubmit={submit}>
      <div className="editor-fields">
        <div>
          <div className="editor-name">
            {usualIcon !== undefined && (
              <button
                type="button"
                className="icon-choice"
                aria-label={`Choose an icon for ${name || usualName}`}
                aria-expanded={picking === 'own'}
                data-tip="Choose icon"
                onClick={() => setPicking(picking === 'own' ? null : 'own')}
              >
                <AppIcon icon={ownIcon || usualIcon} fallback={fallback} />
              </button>
            )}
            <label className="field">
              <span>Name</span>
              <input type="text" value={name} maxLength={60} placeholder={usualName} onChange={(event) => setName(event.target.value)} />
            </label>
          </div>
          <small>
            Only MagiRack shows this name. {keeper} keeps {usualName}.
          </small>
          {picking === 'own' && (
            <IconPicker
              name={usualName}
              selected={ownIcon || (usualIcon ?? '')}
              onSelect={(icon) => {
                setOwnIcon(icon === usualIcon ? '' : icon)
                setPicking(null)
              }}
            />
          )}
        </div>
        <section>
          <div className="section-title">
            <h3>Apps</h3>
            <p>Shown with their icon, one click opens them in a new tab</p>
          </div>
          {apps.length === 0 && hint && <p className="editor-hint">{hint}</p>}
          <ul className="editor-apps">
            {apps.map((app) => (
              <li key={app.key}>
                <div className="editor-app">
                  <button
                    type="button"
                    className="icon-choice"
                    aria-label={`Choose an icon for ${app.name || 'this app'}`}
                    aria-expanded={picking === app.key}
                    data-tip="Choose icon"
                    onClick={() => setPicking(picking === app.key ? null : app.key)}
                  >
                    <AppIcon icon={app.icon} />
                  </button>
                  <label className="field">
                    <span>App</span>
                    <input
                      type="text"
                      required
                      autoFocus={app.fresh && !app.name}
                      maxLength={60}
                      placeholder="Jellyfin"
                      value={app.name}
                      onChange={(event) => change(app.key, { name: event.target.value })}
                      onBlur={() => findIcon(app)}
                    />
                  </label>
                  <label className="field field-wide">
                    <span>Link</span>
                    <input
                      type="text"
                      inputMode="url"
                      required
                      autoFocus={app.fresh && app.name !== ''}
                      placeholder="https://jellyfin.example.com"
                      spellCheck={false}
                      autoCapitalize="off"
                      value={app.url}
                      onChange={(event) => change(app.key, { url: event.target.value })}
                      onBlur={() => change(app.key, { url: complete(app.url) })}
                    />
                  </label>
                  <button
                    type="button"
                    className="icon-button"
                    aria-label={`Remove ${app.name || 'this app'}`}
                    data-tip="Remove"
                    onClick={() => setApps(apps.filter(({ key }) => key !== app.key))}
                  >
                    <CloseIcon />
                  </button>
                </div>
                {picking === app.key && (
                  <IconPicker
                    name={app.name || usualName}
                    selected={app.icon}
                    onSelect={(icon) => {
                      change(app.key, { icon })
                      setPicking(null)
                    }}
                  />
                )}
              </li>
            ))}
          </ul>
          <button type="button" className="button" onClick={add}>
            <PlusIcon />
            Add app
          </button>
        </section>
      </div>
      <div className="editor-actions">
        {error && (
          <p className="problem" role="alert">
            {error}
          </p>
        )}
        <button type="button" className="button" onClick={onDone}>
          Cancel
        </button>
        <button type="submit" className="button primary" disabled={busy}>
          Save
        </button>
      </div>
    </form>
  )
}
