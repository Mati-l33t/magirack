import { useFrame, useThree } from '@react-three/fiber'
import { useEffect, useState } from 'react'
import { source } from '../data/source'
import type { Backups, HostTask } from '../data/types'
import { useApp } from '../state/app'
import { fitsConsole, useOverviewNear } from '../state/consoleScreen'
import { useFrameSize } from '../state/frame'
import { isLocked, useSession } from '../state/session'
import { useTelemetry } from '../state/telemetry'
import { useServers } from '../state/hosts'
import { useDockers, useNasServers } from '../state/nas'
import { useRackAttention } from '../state/useAttention'
import { useNow } from '../state/useNow'
import { useRequest } from '../state/useRequest'
import { clock, duration } from '../ui/format'
import { power } from './power'
import { programme, warmest } from './programme'
import { drawStandby, drawStatus, drawTitle, loadFonts } from './screenPicture'
import type { Picture, StandbyPicture, StatusPicture, Style, Tone } from './screenPicture'

const TASK_REFRESH_SECONDS = 3
const BACKUP_REFRESH_SECONDS = 120
/** How long each picture stays. */
const TURN_SECONDS = 9

/** Changes the picture on the screen. One with another ID replaces the last one with a short movement. */
export type Paint = (draw: (c: CanvasRenderingContext2D) => void, id: string) => void

interface PictureProps {
  paint: Paint
  style: Style
}

/** Draws again whenever the picture changes, which is compared by its content. */
function usePicture<T>(
  { paint, style }: PictureProps,
  draw: (c: CanvasRenderingContext2D, picture: T, style: Style) => void,
  picture: T,
  id: string,
) {
  const content = JSON.stringify(picture)
  useEffect(() => {
    const drawn = JSON.parse(content) as T
    paint((c) => draw(c, drawn, style), id)
  }, [paint, style, draw, content, id])
}

/** Order in which the devices come on, from the bottom of the rack. */
const STARTUP = ['ups', 'nas', 'docker', 'server', 'firewall', 'switch'] as const
const NAMES = { ups: 'battery backup', nas: 'storage', docker: 'docker', server: 'server', firewall: 'firewall', switch: 'network switch' }
const SEVERAL_SERVERS = 'servers'

type Feed = Pick<ReturnType<typeof useTelemetry.getState>, 'ready' | 'current' | 'problem'>

function deviceState(id: (typeof STARTUP)[number], started: boolean, { ready, current, problem }: Feed): { state: string; tone: Tone } {
  if (!started) return { state: 'standby', tone: 'muted' }
  if (!ready && !problem) return { state: 'starting', tone: 'text' }
  const { hosts, nasServers, dockers } = current
  const devices = id === 'server' ? hosts : id === 'nas' ? nasServers : id === 'docker' ? dockers : [current[id]]
  const silent = devices.filter((device) => device?.problem).length
  if (problem || silent > 0) return { state: silent > 0 && devices.length > 1 ? `${silent} no answer` : 'no answer', tone: 'failed' }
  return { state: 'running', tone: 'ok' }
}

/** Sign-in page and startup of the rack. */
function Standby(props: PictureProps) {
  const integrations = useApp((state) => state.integrations)
  const typed = useSession((state) => state.typed)
  const locked = useSession(isLocked)
  const telemetry = useTelemetry()
  const several = useServers().length > 1
  const present = { ...integrations, server: true, nas: useNasServers().length > 0, docker: useDockers().length > 0 }
  const holdsForm = useThree(({ size }) => fitsConsole(size.width, size.height))
  const [started, setStarted] = useState(0)

  useFrame(() => {
    const count = Math.floor(power.level * (STARTUP.length + 1))
    if (count !== started) setStarted(count)
  })

  const picture: StandbyPicture = {
    devices: STARTUP.filter((id) => present[id])
      .map((id) => ({ name: id === 'server' && several ? SEVERAL_SERVERS : NAMES[id], ...deviceState(id, STARTUP.indexOf(id) < started, telemetry) }))
      .reverse(),
    typed: holdsForm || !locked ? null : typed,
    starting: !locked,
  }
  usePicture(props, drawStandby, picture, 'standby')
  return null
}

/** The latest tasks of all servers. One that does not answer leaves the others alone. */
async function latestTasks(hosts: string[]) {
  const lists = await Promise.all(hosts.map((id) => source.hostTasks(id, false).catch((): HostTask[] => [])))
  return lists.flat().sort((a, b) => b.startedAt - a.startedAt)
}

async function allBackups(hosts: string[]) {
  const lists = await Promise.all(hosts.map((id) => source.backups(id).then(({ guests }) => guests, (): Backups['guests'] => [])))
  return lists.flat()
}

/** Counts the seconds that a picture has been shown. A hidden window waits. */
function useTurn(still: boolean) {
  const [turn, setTurn] = useState(0)
  useEffect(() => {
    if (still) return
    const timer = setInterval(() => {
      if (!document.hidden) setTurn((count) => count + 1)
    }, TURN_SECONDS * 1000)
    return () => clearInterval(timer)
  }, [still])
  return turn
}

/** Keeps a value while the overview lies on the screen, so that the picture below is the same when it leaves. */
function useKept<T>(value: T, still: boolean) {
  const [kept, setKept] = useState(value)
  if (!still && kept !== value) setKept(value)
  return kept
}

function Status(props: PictureProps) {
  const still = useOverviewNear()
  const { current, history, window, problem, past } = useTelemetry()
  const attention = useRackAttention()
  const heat = useApp((state) => state.heat)
  const opened = useKept(useApp((state) => state.selected), still)
  const hasPanel = useKept(useFrameSize(({ left, bottom }) => left + bottom > 0), still)
  const { hosts } = current
  const answering = hosts.filter((host) => !host.problem).map(({ id }) => id)
  const servers = answering.join()
  const { data: tasks } = useRequest(`console tasks ${servers}`, () => latestTasks(answering), TASK_REFRESH_SECONDS)
  const { data: backups } = useRequest(`console backups ${servers}`, () => allBackups(answering), BACKUP_REFRESH_SECONDS)
  const present = useNow()
  const now = past ? current.time : present
  const count = useTurn(still)

  // The lists of Proxmox are about the present.
  const material = { current, history, window, attention, tasks: past ? [] : (tasks ?? []), backups: past ? [] : (backups ?? []) }
  const warm = heat ? warmest(current) : null
  const turns = warm ? [{ id: 'heat', picture: warm }] : programme(material, { opened, hasPanel })
  const turn = count % turns.length
  const lost: Picture | null = problem && {
    kind: 'tally',
    title: 'No connection',
    value: clock(problem.since),
    note: problem.title,
    tone: 'failed',
    marks: [],
    rows: [],
  }
  const single = hosts.length === 1 ? hosts[0] : null
  const status: StatusPicture = {
    name: single?.name ?? (hosts.length > 0 ? `${hosts.length} servers` : 'MagiRack'),
    uptime: single ? `up ${duration(single.uptime)}` : hosts.length > 0 ? `${answering.length} running` : '',
    clock: clock(now),
    turn: lost ? 0 : turn,
    turns: lost ? 1 : turns.length,
    picture: lost ?? turns[turn].picture,
  }
  usePicture(props, drawStatus, status, lost ? 'lost' : turns[turn].id)
  return null
}

function Title({ note, ...props }: PictureProps & { note: string }) {
  usePicture(props, drawTitle, note, 'title')
  return null
}

/** Decides what the screen of the rack console shows. */
export function ConsolePicture(props: PictureProps) {
  const locked = useSession(isLocked)
  const ready = useTelemetry((state) => state.ready)
  const problem = useTelemetry((state) => state.problem)
  const [started, setStarted] = useState(() => useSession.getState().phase === 'open')
  const [fonts, setFonts] = useState(false)

  useEffect(() => {
    loadFonts().finally(() => setFonts(true))
  }, [])
  useFrame(() => {
    const running = !locked && power.level === 1
    if (running !== started) setStarted(running)
  })

  if (!fonts) return null
  if (!started) return <Standby {...props} />
  if (problem?.setup) return <Title {...props} note="Waiting for a server" />
  if (!ready) return <Title {...props} note={problem ? problem.title : 'Waiting for data'} />
  return <Status {...props} />
}
