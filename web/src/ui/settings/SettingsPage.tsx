import { useEffect, useState } from 'react'
import type { FormEvent, ReactNode } from 'react'
import { send } from '../../data/api'
import { isDemo } from '../../data/source'
import { useApp } from '../../state/app'
import type { IntegrationId, Quality } from '../../state/app'
import { closeSettings, openSettings } from '../../state/route'
import { useRelease } from '../../state/release'
import { useIsOwner, useSession } from '../../state/session'
import { CloseIcon } from '../icons'
import { Segments } from '../Segments'
import type { Choice } from '../Segments'
import { AboutSettings } from './AboutSettings'
import { AddDevice } from './AddDevice'
import type { DeviceChoice } from './AddDevice'
import { AlertSettings } from './AlertSettings'
import { BackupServerSettings } from './BackupServerSettings'
import { BrandSettings } from './BrandSettings'
import { useConnectionStates } from './connectionState'
import { DockerSettings } from './DockerSettings'
import { FirewallSettings } from './FirewallSettings'
import { InstallSettings } from './InstallSettings'
import { NasSettings } from './NasSettings'
import { ProxmoxSettings } from './ProxmoxSettings'
import { KnownProxies, ProxyHint } from './ProxySettings'
import { SectionIcon } from './SectionIcon'
import { Setting } from './Setting'
import { SignSettings } from './SignSettings'
import { SwitchSettings } from './SwitchSettings'
import { ThemeChoice } from './ThemeChoice'
import { TwoFactorSettings } from './TwoFactorSettings'
import { UpsSettings } from './UpsSettings'
import { ViewLoginSettings } from './ViewLoginSettings'
import { WebsiteSettings } from './WebsiteSettings'

const QUALITIES: Choice<Quality>[] = [
  { id: 'auto', name: 'Auto' },
  { id: 'high', name: 'High' },
  { id: 'low', name: 'Low' },
]

function Appearance() {
  const { quality, setQuality } = useApp()
  const owner = useIsOwner()
  return (
    <>
      <ThemeChoice />
      <Setting title="Graphics quality" detail="Auto lowers the quality when the rack does not move smoothly.">
        <Segments label="Graphics quality" options={QUALITIES} value={quality} onChange={setQuality} />
      </Setting>
      {owner && <BrandSettings />}
      <SignSettings />
    </>
  )
}

function SignOut() {
  const signOut = useSession((state) => state.signOut)
  return (
    <Setting title="This browser" detail="You stay signed in for 30 days.">
      <button type="button" className="button" onClick={signOut}>
        Sign out
      </button>
    </Setting>
  )
}

function Account() {
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState<{ text: string; failed: boolean } | null>(null)

  const change = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const form = event.currentTarget
    const values = new FormData(form)
    setBusy(true)
    setMessage(null)
    try {
      await send('POST', 'password', { current: values.get('current'), next: values.get('next') })
      form.reset()
      setMessage({ text: 'Password changed. Other browsers are signed out.', failed: false })
    } catch (problem) {
      setMessage({ text: (problem as Error).message, failed: true })
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <TwoFactorSettings />
      <form className="card connect-form connect-fields" onSubmit={change}>
        <h4>Change your password</h4>
        <input type="text" name="username" autoComplete="username" value="admin" readOnly hidden />
        <label className="field">
          <span>Current password</span>
          <input type="password" name="current" required autoComplete="current-password" />
        </label>
        <label className="field">
          <span>New password, at least 10 characters</span>
          <input type="password" name="next" required minLength={10} autoComplete="new-password" />
        </label>
        <button type="submit" className="button primary" disabled={busy}>
          {busy ? 'Changing' : 'Change password'}
        </button>
      </form>
      {message && (
        <p className={message.failed ? 'problem' : undefined} role="status">
          {message.text}
        </p>
      )}
      <ViewLoginSettings />
      <KnownProxies />
      <SignOut />
    </>
  )
}

/** Switches a device of the demo on and off. */
function Integration({ id, name }: { id: IntegrationId; name: string }) {
  const { integrations, setIntegration } = useApp()
  return (
    <label className="card toggle">
      <span>Show {name} in the rack</span>
      <input type="checkbox" role="switch" checked={integrations[id]} onChange={(event) => setIntegration(id, event.target.checked)} />
    </label>
  )
}

interface Section extends DeviceChoice {
  body: () => ReactNode
}

const DEVICES: Section[] = [
  { id: 'proxmox', name: 'Proxmox', detail: 'Servers, VMs and containers', several: true, body: ProxmoxSettings },
  {
    id: 'backup-server',
    name: 'Proxmox Backup Server',
    detail: 'Backups of every machine, damaged ones, storage and failed jobs',
    several: true,
    body: BackupServerSettings,
  },
  { id: 'nas', name: 'NAS', detail: 'OpenMediaVault, TrueNAS, Debian or Ubuntu', several: true, body: NasSettings },
  { id: 'docker', name: 'Docker', detail: 'Servers with containers, also those that you manage with Portainer', several: true, body: DockerSettings },
  {
    id: 'pfsense',
    name: 'pfSense',
    detail: 'Internet traffic, blocked connections and your networks',
    body: isDemo ? () => <Integration id="firewall" name="pfSense" /> : FirewallSettings,
  },
  {
    id: 'switch',
    name: 'Network switch',
    detail: 'Ports, link speed and traffic',
    body: isDemo ? () => <Integration id="switch" name="the network switch" /> : SwitchSettings,
  },
  {
    id: 'ups',
    name: 'UPS',
    detail: 'Battery backup: power cuts, charge and load',
    body: isDemo ? () => <Integration id="ups" name="the UPS" /> : UpsSettings,
  },
  { id: 'websites', name: 'Websites', detail: 'Alerts when a page is down or its certificate runs out', body: WebsiteSettings },
]

const APPEARANCE: Section = { id: 'appearance', name: 'Appearance', detail: 'The room, the graphics and the names', body: Appearance }
const INSTALL: Section = { id: 'install', name: 'Install app', detail: 'An icon of its own, without the browser around it', body: InstallSettings }
const ABOUT: Section = { id: 'about', name: 'About', detail: 'Version and updates', body: AboutSettings }

interface Group {
  group: string
  items: Section[]
}

const SECTIONS: Group[] = [
  {
    group: 'Devices',
    items: [
      ...DEVICES,
      { id: 'add', name: 'Add a device', detail: 'Everything is optional, and you can remove it again', body: () => <AddDevice choices={DEVICES} /> },
    ],
  },
  {
    group: 'MagiRack',
    items: [
      { id: 'alerts', name: 'Alerts', detail: 'Messages by phone, chat or email, and what counts as a problem', body: AlertSettings },
      APPEARANCE,
      INSTALL,
      ...(isDemo ? [] : [{ id: 'account' as const, name: 'Account', detail: 'Two-factor login and passwords', body: Account }]),
      ABOUT,
    ],
  },
]

/** What the view-only login can set, all of it only for its own browser. */
const VIEW_SECTIONS: Group[] = [
  {
    group: 'MagiRack',
    items: [APPEARANCE, INSTALL, { id: 'account', name: 'Account', detail: 'This login can look, but not change anything', body: SignOut }, ABOUT],
  },
]

/** On phones the sections are a row that is wider than the screen. */
const showTab = (tab: HTMLElement | null) => {
  tab?.scrollIntoView({ block: 'nearest', inline: 'center' })
}

export function SettingsPage() {
  const settings = useApp((state) => state.settings)
  const hasUpdate = useRelease((state) => state.status?.available != null)
  const stateOf = useConnectionStates()
  const owner = useIsOwner()
  const open = settings !== null

  useEffect(() => {
    if (!open) return
    const leave = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !event.defaultPrevented) closeSettings()
    }
    document.addEventListener('keydown', leave)
    return () => document.removeEventListener('keydown', leave)
  }, [open])

  if (!settings) return null
  const groups = owner ? SECTIONS : VIEW_SECTIONS
  const sections = groups.flatMap(({ items }) => items)
  const { id: current, name: title, detail, body: Body } = sections.find(({ id }) => id === settings) ?? sections[0]
  const connection = stateOf(current)
  return (
    <article
      className="settings-page"
      aria-label="Settings"
      onPointerDown={({ target, currentTarget }) => {
        if (target === currentTarget) closeSettings()
      }}
    >
      <div className="settings-sheet glass">
        <nav aria-label="Settings">
          <h2>Settings</h2>
          {groups.map(({ group, items }) => (
            <section key={group}>
              <h3>{group}</h3>
              {items.map(({ id, name }) => {
                const state = stateOf(id)
                // The list stays short, and "Add a device" has the rest.
                if (state?.level === 'none' && id !== current) return null
                return (
                  <button
                    key={id}
                    type="button"
                    ref={id === current ? showTab : undefined}
                    aria-current={id === current ? 'page' : undefined}
                    onClick={() => openSettings(id)}
                  >
                    <span className="settings-icon">
                      <SectionIcon section={id} />
                    </span>
                    <span>
                      {name}
                      {state && <small data-level={state.level}>{state.text}</small>}
                    </span>
                    {id === 'about' && hasUpdate && <span className="dot" role="img" aria-label="Update available" />}
                  </button>
                )
              })}
            </section>
          ))}
        </nav>
        <header key={`${current} heading`}>
          <span className="page-icon" data-online={connection && connection.level !== 'none' ? connection.level === 'ok' : undefined}>
            <SectionIcon section={current} />
          </span>
          <div>
            <h3>{title}</h3>
            <p>{detail}</p>
          </div>
          <button type="button" className="icon-button" aria-label="Close settings" onClick={closeSettings}>
            <CloseIcon />
          </button>
        </header>
        <div className="settings-body" key={current}>
          {!isDemo && owner && <ProxyHint />}
          <Body />
        </div>
      </div>
    </article>
  )
}
