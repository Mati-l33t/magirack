import { demoSource } from './demoSource'
import { liveSource } from './liveSource'
import type {
  AlertOptions,
  AlertRules,
  AlertSettings,
  Backups,
  ConnectionForm,
  ConnectionInfo,
  ControlInfo,
  FirewallTopic,
  DockerInfo,
  GuestDetails,
  GuestTask,
  HistoryPoint,
  HistorySize,
  HostTask,
  Icon,
  ImageUpdates,
  Journal,
  LogLine,
  LogQuery,
  NasInfo,
  NasItem,
  NasStop,
  PacketQuery,
  Packets,
  PacketTotals,
  PastAlert,
  PowerAction,
  PowerCut,
  Problem,
  Profile,
  RecordedPoint,
  ReportSetup,
  SeenDevice,
  SignChanges,
  SnmpInfo,
  SystemInfo,
  TargetForm,
  Telemetry,
  Update,
  UpsInfo,
  TrueNasForm,
} from './types'

/**
 * What the owner can allow: start and stop guests or open their consoles, for one Proxmox connection,
 * or start and stop things on the NAS.
 */
export type Permission = { of: 'guests' | 'consoles' | 'docker'; connection: number } | { of: 'nas' | 'truenas' }

/** Devices that are read over SNMP. */
export type NetworkDevice = 'firewall' | 'switch'

export type StoredRange = 'hour' | 'day' | 'week' | 'month' | 'year'

export interface FeedEvents {
  /** The first call brings recent history, later ones a single sample. */
  samples: (samples: Telemetry[], replace: boolean) => void
  problem: (problem: Problem | null) => void
  signedOut: () => void
}

/** Servers and guests are named by their `id` and `key`. */
export interface Source {
  /** Starts the live feed and returns a function that stops it. */
  connect: (events: FeedEvents) => () => void
  hostHistory: (host: string, range: StoredRange) => Promise<HistoryPoint[]>
  guestHistory: (guest: string, range: StoredRange) => Promise<HistoryPoint[]>
  /** The rack at the end of several periods that follow each other. Null where nothing was recorded. */
  moments: (from: number, step: number, count: number) => Promise<(Telemetry | null)[]>
  /** Recorded averages of a server, by its ID, or of the NAS or firewall. */
  recorded: (device: string, range: StoredRange) => Promise<RecordedPoint[]>
  historySize: () => Promise<HistorySize>
  /** Alerts that were there in a period, the newest first. */
  pastAlerts: (from: number, to: number) => Promise<PastAlert[]>
  /** Hides an alert for some hours, or until it is solved when that is zero. */
  muteAlert: (key: string, hours: number) => Promise<void>
  unmuteAlert: (key: string) => Promise<void>
  alertSettings: () => Promise<AlertSettings>
  saveAlertSettings: (options: AlertOptions, rules: AlertRules) => Promise<void>
  /** Sends a test message, and saves the target only when it got through. */
  addTarget: (form: TargetForm) => Promise<void>
  changeTarget: (id: string, serious: boolean) => Promise<void>
  removeTarget: (id: string) => Promise<void>
  testTarget: (id: string) => Promise<void>
  /** An empty address turns it off. */
  saveHeartbeat: (address: string) => Promise<void>
  guestDetails: (guest: string) => Promise<GuestDetails>
  guestTasks: (guest: string) => Promise<GuestTask[]>
  /** With the ID of a guest, only its part of a backup is returned. */
  taskLog: (host: string, taskId: string, guestId?: number) => Promise<string[]>
  hostTasks: (host: string, onlyFailed: boolean) => Promise<HostTask[]>
  journal: (host: string) => Promise<Journal>
  seenDevices: () => Promise<SeenDevice[]>
  system: (host: string) => Promise<SystemInfo>
  backups: (host: string) => Promise<Backups>
  updates: (host: string) => Promise<Update[]>
  saveProfile: (guest: string, profile: Profile) => Promise<void>
  saveNasProfile: (item: NasItem, profile: Profile) => Promise<void>
  imageUpdates: () => Promise<ImageUpdates>
  setImageUpdates: (automatic: boolean) => Promise<void>
  /** The search goes on after the answer. */
  checkImages: () => Promise<void>
  saveSigns: (signs: SignChanges) => Promise<void>
  searchIcons: (query: string) => Promise<Icon[]>
  /** Returns the ID of the new icon. */
  uploadIcon: (file: File) => Promise<string>
  iconUrl: (id: string) => string
  connections: () => Promise<ConnectionInfo[]>
  /** Adds a server or cluster, or replaces the key of a connection. */
  connectServer: (form: ConnectionForm, connection?: number) => Promise<void>
  disconnectServer: (connection: number) => Promise<void>
  nas: () => Promise<NasInfo>
  /** The newest matching lines, the oldest of them first. */
  nasLog: (query: LogQuery) => Promise<LogLine[]>
  /** What an app on the NAS wrote lately. */
  nasAppLog: (app: string, query: LogQuery) => Promise<LogLine[]>
  /** Latest first. */
  nasStops: () => Promise<NasStop[]>
  connectNas: (code: string) => Promise<void>
  connectTrueNas: (form: TrueNasForm) => Promise<void>
  disconnectNas: () => Promise<void>
  snmp: (device: NetworkDevice) => Promise<SnmpInfo>
  /** How to install the program on the firewall. An empty address lets the server choose one. */
  reportSetup: (address: string) => Promise<ReportSetup>
  /** Entries of the firewall log, the newest first. */
  packets: (query: PacketQuery) => Promise<Packets[]>
  packetTotals: () => Promise<PacketTotals>
  /** The newest matching lines of the other logs, the oldest of them first. */
  firewallLog: (query: LogQuery, topic: FirewallTopic) => Promise<LogLine[]>
  ups: () => Promise<UpsInfo>
  /** Without a name, the only UPS of the server is used. */
  connectUps: (address: string, name: string) => Promise<void>
  disconnectUps: () => Promise<void>
  /** The newest first. */
  powerCuts: () => Promise<PowerCut[]>
  /** Without a community string the generated one is used. */
  connectSnmp: (device: NetworkDevice, address: string, community: string) => Promise<void>
  disconnectSnmp: (device: NetworkDevice) => Promise<void>
  /** Ends when Proxmox has finished the task, and fails with its reason. */
  powerGuest: (host: string, guest: string, action: PowerAction) => Promise<void>
  dockers: () => Promise<DockerInfo>
  connectDocker: (code: string) => Promise<void>
  disconnectDocker: (id: number) => Promise<void>
  powerNasItem: (item: NasItem, action: PowerAction) => Promise<void>
  /** Address of the connection to the console of a guest. */
  openConsole: (guest: string) => WebSocket
  control: (permission: Permission) => Promise<ControlInfo>
  /** Proxmox and TrueNAS need the code of another key. */
  enableControl: (permission: Permission, code: string) => Promise<void>
  disableControl: (permission: Permission) => Promise<void>
}

/** Simulated data for trying the app without a server. */
export const isDemo = import.meta.env.MODE === 'demo' || new URLSearchParams(location.search).has('demo')

export const source: Source = isDemo ? demoSource : liveSource
