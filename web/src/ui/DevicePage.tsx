import type { ReactNode } from 'react'
import { useEffect } from 'react'
import type { NeighbourId, Problem } from '../data/types'
import { useApp } from '../state/app'
import type { DeviceId } from '../state/app'
import { titleOf, useOpenedHost } from '../state/hosts'
import { findNas, NasContext, systemOf } from '../state/nas'
import { dockerDevice, isBox, isDocker, isNas, isServer, leaveDevice, nasDevice, openSection, openSettings, serverDevice } from '../state/route'
import type { SettingsSection } from '../state/route'
import { useIsOwner } from '../state/session'
import { signOf } from '../state/signs'
import { useTelemetry } from '../state/telemetry'
import { DeviceIcon } from './DeviceIcon'
import { weekday } from './format'
import { BackIcon, ExpandIcon, ShrinkIcon } from './icons'
import { MarkedNav } from './MarkedNav'
import { FirewallPage } from './pages/FirewallPage'
import { NasPage } from './pages/NasPage'
import { ServerPage } from './pages/ServerPage'
import { SwitchPage } from './pages/SwitchPage'
import { UpsPage } from './pages/UpsPage'

interface Page {
  title: string
  settings: SettingsSection
  body: () => ReactNode
}

const SERVER_PAGE: Page = { title: 'Proxmox server', settings: 'proxmox', body: ServerPage }
const DOCKER_PAGE: Page = { title: 'Docker server', settings: 'docker', body: NasPage }
const NAS_PAGE: Page = { title: 'NAS', settings: 'nas', body: NasPage }
const PAGES: Record<NeighbourId, Page> = {
  firewall: { title: 'pfSense', settings: 'pfsense', body: FirewallPage },
  switch: { title: 'Network switch', settings: 'switch', body: SwitchPage },
  ups: { title: 'Battery backup', settings: 'ups', body: UpsPage },
}

/** Leads from one server to the same page of the next. */
function Servers({ selected }: { selected: DeviceId }) {
  const section = useApp((state) => state.section)
  const current = useTelemetry((state) => state.current)
  const servers: { id: DeviceId; name: string; problem: Problem | null }[] = isServer(selected)
    ? current.hosts.map((host) => ({ id: serverDevice(host.id), name: titleOf(host), problem: host.problem }))
    : (isDocker(selected) ? current.dockers : current.nasServers).map(({ id, problem }) => {
        const device = isDocker(selected) ? dockerDevice(id) : nasDevice(id)
        return { id: device, name: signOf(current, device), problem }
      })
  if (servers.length < 2) return null
  return (
    <MarkedNav className="servers" label="Servers">
      {servers.map(({ id, name, problem }) => (
        <button key={id} type="button" aria-current={id === selected} onClick={() => openSection(id, section)}>
          {name}
          {problem && <span className="dot" role="img" aria-label="No answer" />}
        </button>
      ))}
    </MarkedNav>
  )
}

/** Lists from the devices themselves are always about the present. */
function PastNote() {
  const time = useTelemetry(({ past, current }) => (past ? current.time : null))
  const endsThere = useApp(({ selected, section }) => selected !== null && isNas(selected) && section === 'logs')
  if (time === null) return null
  return (
    <p className="past-note">
      This is how it was on {weekday(time)}. {endsThere ? 'The log ends there.' : 'Logs, tasks and backups are from now.'}
    </p>
  )
}

function NotConnected({ title, settings }: { title: string; settings: SettingsSection }) {
  if (!useIsOwner()) return <p className="page-body empty">{title} is not connected</p>
  return (
    <section className="page-body permission">
      <h3>{title} is not connected</h3>
      <p>The settings explain how to connect it.</p>
      <button type="button" className="button primary" onClick={() => openSettings(settings)}>
        Open the settings
      </button>
    </section>
  )
}

export function DevicePage() {
  const { selected, fullscreen, setFullscreen } = useApp()
  const host = useOpenedHost()
  const box = useTelemetry(({ current }) => (selected && isBox(selected) ? findNas(current, selected) : undefined))
  const neighbour = useTelemetry(({ current }) => (selected && !isServer(selected) && !isBox(selected) ? current[selected] : null))
  const ready = useTelemetry((state) => state.ready)
  const lost = useTelemetry((state) => state.problem !== null)
  const empty = useTelemetry((state) => Boolean(state.problem?.setup))
  const source = host ?? box ?? neighbour
  const isDockerPage = selected !== null && isDocker(selected)
  const places = host ? [host.name, host.cluster && `cluster ${host.cluster}`] : isDockerPage ? [box?.name, box?.name && systemOf(box)] : [source?.name]
  const name = places.filter(Boolean).join(' · ')

  useEffect(() => {
    if (!selected) return
    const leave = (event: KeyboardEvent) => {
      const { guestKey, nasItem, settings } = useApp.getState()
      if (event.key !== 'Escape' || event.defaultPrevented || guestKey !== null || nasItem !== null || settings !== null) return
      if (fullscreen) setFullscreen(false)
      else leaveDevice()
    }
    document.addEventListener('keydown', leave)
    return () => document.removeEventListener('keydown', leave)
  }, [selected, fullscreen, setFullscreen])

  if (!selected) return null
  const { title: usual, settings, body: Body } = isServer(selected) ? SERVER_PAGE : isDocker(selected) ? DOCKER_PAGE : isNas(selected) ? NAS_PAGE : PAGES[selected]
  const title = isNas(selected) ? systemOf(box) : usual
  const resize = fullscreen ? 'Show the rack' : 'Full screen'
  return (
    <article key={selected} className="page glass" data-fullscreen={fullscreen} aria-label={title}>
      <header>
        <button type="button" className="icon-button" aria-label="Back" onClick={leaveDevice}>
          <BackIcon />
        </button>
        <span className="page-icon" data-online={source ? source.problem === null && !lost : undefined}>
          <DeviceIcon device={selected} />
        </span>
        <div>
          <h2>{title}</h2>
          <p>{name}</p>
        </div>
        <button type="button" className="icon-button resize" aria-label={resize} data-tip={resize} onClick={() => setFullscreen(!fullscreen)}>
          {fullscreen ? <ShrinkIcon /> : <ExpandIcon />}
        </button>
      </header>
      {!ready && !empty && <p className="page-body empty">Waiting for data</p>}
      <PastNote />
      {ready && (isServer(selected) || isBox(selected)) && <Servers selected={selected} />}
      {ready && source && (
        <NasContext value={isBox(selected) ? selected : 'nas'}>
          <Body />
        </NasContext>
      )}
      {(ready || empty) && !source && <NotConnected title={title} settings={settings} />}
    </article>
  )
}
