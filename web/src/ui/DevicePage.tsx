import type { ReactNode } from 'react'
import { useEffect } from 'react'
import type { NeighbourId, Problem } from '../data/types'
import { useApp } from '../state/app'
import type { DeviceId } from '../state/app'
import { titleOf, useOpenedHost } from '../state/hosts'
import { dockerTitle, findDocker, systemOf, useNasSystem } from '../state/nas'
import { dockerDevice, isDocker, isServer, leaveDevice, openSection, openSettings, serverDevice } from '../state/route'
import type { SettingsSection } from '../state/route'
import { useTelemetry } from '../state/telemetry'
import { DeviceIcon } from './DeviceIcon'
import { weekday } from './format'
import { BackIcon, ExpandIcon, ShrinkIcon } from './icons'
import { MarkedNav } from './MarkedNav'
import { DockerPage } from './pages/DockerPage'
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
const DOCKER_PAGE: Page = { title: 'Docker server', settings: 'docker', body: DockerPage }
const PAGES: Record<NeighbourId, Page> = {
  nas: { title: 'NAS', settings: 'nas', body: NasPage },
  firewall: { title: 'pfSense', settings: 'pfsense', body: FirewallPage },
  switch: { title: 'Network switch', settings: 'switch', body: SwitchPage },
  ups: { title: 'Battery backup', settings: 'ups', body: UpsPage },
}

/** On small displays the servers are a row that is wider than the page. */
const showButton = (button: HTMLElement | null) => {
  button?.scrollIntoView({ block: 'nearest', inline: 'center' })
}

/** Leads from one server to the same page of the next. */
function Servers({ selected }: { selected: DeviceId }) {
  const section = useApp((state) => state.section)
  const current = useTelemetry((state) => state.current)
  const servers: { id: DeviceId; name: string; problem: Problem | null }[] = isDocker(selected)
    ? current.dockers.map((docker) => ({ id: dockerDevice(docker.id), name: dockerTitle(current, docker), problem: docker.problem }))
    : current.hosts.map((host) => ({ id: serverDevice(host.id), name: titleOf(host), problem: host.problem }))
  if (servers.length < 2) return null
  return (
    <MarkedNav className="servers" label="Servers">
      {servers.map(({ id, name, problem }) => (
        <button key={id} type="button" ref={id === selected ? showButton : undefined} aria-current={id === selected} onClick={() => openSection(id, section)}>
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
  const endsThere = useApp(({ selected, section }) => selected === 'nas' && section === 'logs')
  if (time === null) return null
  return (
    <p className="past-note">
      This is how it was on {weekday(time)}. {endsThere ? 'The log ends there.' : 'Logs, tasks and backups are from now.'}
    </p>
  )
}

function NotConnected({ title, settings }: { title: string; settings: SettingsSection }) {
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
  const docker = useTelemetry(({ current }) => (selected && isDocker(selected) ? findDocker(current, selected) : undefined))
  const neighbour = useTelemetry(({ current }) => (selected && !isServer(selected) && !isDocker(selected) ? current[selected] : null))
  const ready = useTelemetry((state) => state.ready)
  const lost = useTelemetry((state) => state.problem !== null)
  const nasSystem = useNasSystem()
  const empty = useTelemetry((state) => Boolean(state.problem?.setup))
  const source = host ?? docker ?? neighbour
  const places = host ? [host.name, host.cluster && `cluster ${host.cluster}`] : docker ? [docker.name, docker.name && systemOf(docker)] : [neighbour?.name]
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
  const { title: usual, settings, body: Body } = isServer(selected) ? SERVER_PAGE : isDocker(selected) ? DOCKER_PAGE : PAGES[selected]
  const title = selected === 'nas' ? nasSystem : usual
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
      {ready && (isServer(selected) || isDocker(selected)) && <Servers selected={selected} />}
      {ready && source && <Body />}
      {(ready || empty) && !source && <NotConnected title={title} settings={settings} />}
    </article>
  )
}
