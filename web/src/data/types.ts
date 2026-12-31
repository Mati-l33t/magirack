/** Sizes are in bytes, network traffic is in Mbit/s and times are in seconds. */

export type Health = 'ok' | 'warning' | 'failed' | 'unknown'

/** Link to something that runs inside a guest. */
export interface App {
  name: string
  url: string
  /** ID of an icon, or empty. */
  icon: string
}

/** What the owner added to a guest or container. An empty name or icon keeps the usual one. */
export interface Profile {
  name: string
  /** Guests have none. */
  icon?: string
  apps: App[]
}

export interface Icon {
  id: string
  name: string
}

export interface Guest {
  /** Number of the connection and ID, as in "1.104". IDs alone are only unique within one server or cluster. */
  key: string
  id: number
  name: string
  proxmoxName: string
  kind: 'vm' | 'lxc'
  running: boolean
  cores: number
  cpu: number
  memoryUsed: number
  memoryTotal: number
  /** Null for VMs, whose disks cannot be read from outside. */
  diskUsed: number | null
  diskTotal: number
  /** Null until the traffic has been measured twice. */
  received: number | null
  sent: number | null
  address: string | null
  uptime: number
  tags: string[]
  apps: App[]
  /** MagiRack itself runs in this guest. */
  self: boolean
  /** Backup that is being made of it right now. */
  backup?: RunningBackup
}

export interface RunningBackup {
  taskId: string
  /** Another backup on the same server has to end first. */
  waiting: boolean
  startedAt: number
  /** From 0 to 1. Proxmox only tells it for virtual machines. */
  progress: number | null
  /** How many seconds the last complete one took. */
  usual: number | null
}

export type PowerAction = 'start' | 'shutdown' | 'reboot' | 'stop'

/** Container or virtual machine of a NAS or of a Docker server. */
export interface NasItem {
  server: BoxId
  kind: 'container' | 'vm' | 'lxc'
  name: string
}

export interface GuestTask {
  id: string
  label: string
  startedAt: number
  /** Null while the task is running. */
  duration: number | null
  user: string
  status: 'running' | 'ok' | 'warning' | 'failed'
  /** Left out when it has to be loaded separately. */
  output?: string[]
}

/** Task of the host or of any guest. */
export interface HostTask extends GuestTask {
  /** Name of the guest, service or storage it was about, or empty. */
  subject: string
}

export interface Journal {
  /** False when the token may not read the system log. */
  allowed: boolean
  lines: string[]
}

/** Lists that Proxmox refuses to show are empty. */
export interface SystemInfo {
  kernel: string
  boot: string
  sockets: number
  cores: number
  threads: number
  load: number[]
  swapUsed: number
  swapTotal: number
  rootUsed: number
  rootTotal: number
  timeZone: string
  nameServers: string[]
  services: Service[]
  interfaces: {
    name: string
    type: string
    active: boolean
    addresses: string[]
    gateway: string
    /** Members of a bridge or bond. */
    ports: string[]
    comment: string
  }[]
  certificates: { file: string; issuer: string; expiresAt: number | null }[]
  devices: { id: string; kind: string; name: string; vendor: string }[]
}

export interface GuestDetails {
  startsWithHost: boolean
  snapshots: { name: string; createdAt: number | null }[]
}

export interface Disk {
  id: string
  model: string
  serial?: string
  /** Empty when the device does not say what it is. */
  kind?: 'ssd' | 'hdd' | 'nvme' | ''
  /** What is on the disk, for example "LVM". */
  use?: string
  capacity: number
  used?: number
  /** From 0 for a quiet disk to 1 for a busy one. */
  activity?: number
  /** Remaining life of an SSD from 0 to 1. */
  lifeLeft: number | null
  temperature: number | null
  health: Health
}

export interface Storage {
  name: string
  type: string
  online: boolean
  used: number
  capacity: number
  /** What may be stored here, for example "backup". */
  content: string[]
  shared: boolean
}

/** ZFS pool. */
export interface Pool {
  name: string
  used: number
  capacity: number
  state: string
  health: Health
}

/** What the owner allows for the guests of a server. */
export interface HostControl {
  /** Start and stop. */
  guests: boolean
  consoles: boolean
  /** The storage for new backups, or empty when nobody may make any. */
  backups: string
}

export interface HostStatus {
  /** Number of the connection and name, as in "1.pve". */
  id: string
  name: string
  /** Name the owner gave to the server, or empty. */
  sign: string
  /** Name of the cluster, or empty. */
  cluster: string
  /** What the owner allows for the guests of the server. */
  control: HostControl
  /** Set while the server cannot be reached. The other values are then the last known ones. */
  problem: Problem | null
  model: string
  processor: string
  version: string
  uptime: number
  cpu: number
  cpuTemperatures: number[]
  /** Revolutions per minute. */
  fanSpeeds: number[]
  memoryUsed: number
  memoryTotal: number
  /** Watts. */
  power: number | null
  /** Number of available updates. */
  updates: number | null
  disks: Disk[]
  pools: Pool[]
  storages: Storage[]
  guests: Guest[]
}

export interface NasDisk extends Disk {
  /** Hours of use, or null. */
  hours: number | null
  /** Explains the health in a few words, or is empty. */
  note: string
}

export interface FileSystem {
  name: string
  type: string
  used: number
  capacity: number
}

/** RAID, ZFS pool or Btrfs file system on several disks. */
export interface DiskArray {
  name: string
  level: string
  capacity: number
  state: string
  health: Health
  /** From 0 to 1 while the array is being checked or rebuilt. */
  progress: number | null
  disks: string[]
  missing: number
}

export interface Service {
  name: string
  description: string
  state: 'running' | 'failed' | 'off'
}

/** Docker container. */
/** What the owner added to a container or machine of the NAS. Old recordings do not have it. */
export interface Custom {
  /** Name to show, or empty for the usual one. */
  title?: string
  ownIcon?: string
  apps?: App[]
}

export interface Container extends Custom {
  id: string
  name: string
  image: string
  /** Compose project, or empty. */
  project: string
  running: boolean
  health: Health
  /** Sentence from Docker, for example "Up 3 days (healthy)". */
  status: string
  cpu: number | null
  memory: number | null
  icon: string
  links: { port: number; url: string }[]
  /** Empty when the image does not tell it. Old recordings do not have it. */
  version?: string
  /** When the image was built, or zero. */
  created?: number
  /** Page with the changes of each version, or empty. */
  notes?: string
  update?: ImageUpdate | null
}

/** A newer version of an image. */
export interface ImageUpdate {
  id: string
  /** Empty when the image does not tell it. */
  version: string
  created: number
  /** Set when the container is fixed to a version. It then needs this other tag. */
  tag: string
  /** The same version, built once more. */
  rebuild: boolean
}

/** Whether MagiRack looks for newer versions of the apps. */
export interface ImageUpdates {
  automatic: boolean
  checking: boolean
  images: number
  checkedAt: number | null
  /** Images that the registry does not show to everybody. */
  private: string[]
  /** Images whose registry has not answered yet. */
  silent: string[]
}

/** Virtual machine of the NAS. */
export interface Machine extends Custom {
  name: string
  kind: 'vm' | 'lxc'
  running: boolean
  state: string
  cores: number
  cpu: number | null
  memoryUsed: number
  memoryTotal: number
}

/** What a NAS or a Docker server tells about itself. */
export interface NasStatus {
  id: number
  /** Name the owner chose for the rack, or empty. */
  sign: string
  /** Containers and virtual machines may be started and stopped. */
  control: boolean
  /** What runs on it, for example "TrueNAS". Empty until it is known, and missing in old recordings. */
  system?: string
  name: string
  model: string
  version: string
  processor: string
  cores: number
  kernel: string
  uptime: number
  cpu: number | null
  temperature: number | null
  memoryUsed: number
  memoryTotal: number
  /** Without the system disk. */
  used: number
  capacity: number
  received: number | null
  sent: number | null
  updates: number | null
  /** An update waits for a restart. */
  restart: boolean
  /** False when the NAS does not share its log. */
  logs: boolean
  /** Tells whether the logs of the apps can be read. Old recordings do not have it. */
  appLogs?: boolean
  /** The program on the NAS is older than this MagiRack. Old recordings do not have it. */
  outdated?: boolean
  /** It went down without a shutdown in the last day. */
  crashed: boolean
  disks: NasDisk[]
  fileSystems: FileSystem[]
  arrays: DiskArray[]
  services: Service[]
  containers: Container[]
  machines: Machine[]
  /** Only for a server that keeps backups. */
  backups?: BackupState
  /** Set while the NAS cannot be reached. The other values are then the last known ones. */
  problem: Problem | null
}

/** Sums up a server that keeps backups. */
export interface BackupState {
  /** What has backups there. A copy in a second store is the same machine. */
  machines: number
  count: number
  /** Time of the latest backup. */
  newest: number | null
  /** Jobs that did not succeed the last time they ran. */
  failed: string[]
  /** Stores that cannot be opened. */
  missing: string[]
}

export interface BackupStore {
  name: string
  note: string
  used: number
  size: number
  /** How many times bigger the backups would be if every one was saved as a whole. */
  saved: number | null
  fullAt: number | null
  /** Why it cannot be opened, or empty. */
  problem: string
}

/** All backups of one machine in one store. */
export interface BackupGroup {
  store: string
  namespace: string
  kind: 'vm' | 'lxc' | 'host'
  id: string
  note: string
  count: number
  newest: number
  size: number
  verified: number
  /** Checked and found damaged. */
  broken: number
}

export interface BackupJob {
  id: string
  label: string
  subject: string
  startedAt: number
  duration: number | null
  status: GuestTask['status']
  message: string
}

export interface BackupList {
  stores: BackupStore[]
  groups: BackupGroup[]
  jobs: BackupJob[]
}

/** One entry of the system log of the NAS, or of the log of an app. */
export interface LogLine {
  /** In microseconds. */
  time: number
  /** From 0 for an emergency to 7 for details. */
  level: number
  /** The program that wrote it. It is empty when all lines are from the same one. */
  source: string
  text: string
}

export interface LogQuery {
  /** Only older lines, in microseconds. */
  before?: number
  /** The least serious level that is included. */
  level: number
  search: string
  limit: number
}

/** A time when the NAS was down. */
export interface NasStop {
  id: number
  /** Last sign of life, in seconds. */
  stoppedAt: number
  backAt: number
  /** It was shut down on purpose. */
  clean: boolean
  /** What the log says about the reason. */
  signs: { title: string; hint: string; count: number; line: LogLine }[]
}

export type NasKind = 'nas' | 'docker'

/** Connection to a NAS or a Docker server as the settings page shows it. */
export interface NasConnection {
  id: number
  kind: NasKind
  /** Read over the API of TrueNAS, without a program on the server. */
  trueNAS: boolean
  /** A Proxmox Backup Server. */
  backup: boolean
  addresses: string[]
  /** Only for servers that are read over their API, like the fingerprint of the certificate. */
  user: string
  fingerprint: string
  /** Empty until the server has answered. */
  system: string
  name: string
  version: string
  problem: Problem | null
}

export interface NasInfo {
  /** The same ones prepare every server. */
  commands: string
  servers: NasConnection[]
}

export interface FirewallNetwork {
  name: string
  /** Name in the system, for example "igb0". */
  device: string
  addresses: string[]
  /** Leads to the internet. */
  internet: boolean
  up: boolean
  /** In Mbit/s, or zero. */
  speed: number
  /** Number of devices seen in the network. */
  devices: number
  received: number | null
  sent: number | null
  /** What was refused when it came in. */
  blockedPerMinute: number | null
  /** Damaged packets since pfSense started. */
  errors: number
}

/** Device that the firewall has talked to recently. */
export interface SeenDevice {
  address: string
  hardware: string
  network: string
  /** Empty for devices that MagiRack does not know. */
  name: string
  /** Page inside the app, or empty. */
  page: string
  /** Description from the DHCP server. */
  note: string
  /** The DHCP server always gives it the same address. */
  fixed: boolean
}

/** A way to the internet or into a tunnel. */
export interface Gateway {
  name: string
  network: string
  address: string
  /** Address that pfSense pings. */
  monitor: string
  default: boolean
  health: Health
  status: string
  /** In milliseconds. Null until pfSense has measured it. */
  delay: number | null
  /** Share of lost packets, from 0 to 1. */
  loss: number | null
}

/** A name that the firewall keeps pointed at its own address. */
export interface DynamicName {
  host: string
  provider: string
  address: string
  /** The address that it should have, or empty when that is not known. */
  current: string
  /** When the provider last got an address, or zero. */
  updated: number
  health: Health
  status: string
}

export interface TunnelPeer {
  name: string
  /** Address in the internet. */
  from: string
  /** Address in the tunnel. */
  address: string
  connected: boolean
  /** When it connected and when it last answered, or zero. */
  since: number
  seen: number
  /** In bytes since it connected. */
  received: number
  sent: number
}

export interface Tunnel {
  kind: string
  name: string
  /** Others connect to it. */
  serves: boolean
  peers: TunnelPeer[]
}

/** What only the program on the firewall can tell. */
export interface FirewallDetails {
  /** When the last report arrived, or zero before the first one. */
  time: number
  /** The reports stopped, and the other values are old. */
  silent: boolean
  /** MagiRack was started and waits for the first report. */
  waiting: boolean
  /** The way to the internet is the first one. */
  gateways: Gateway[]
  dynamicNames: DynamicName[]
  tunnels: Tunnel[]
  temperature: number | null
  /** Messages that pfSense shows to its administrator. */
  notices: { time: number; text: string }[]
  /** Empty when pfSense is up to date or has not looked yet. */
  newVersion: string
  /** When pfSense last looked for a new version, or zero. */
  checked: number
  /** It went off without a shutdown before it started. */
  unclean: boolean
}

/** How to install the program on the firewall. */
export interface ReportSetup {
  /** Where the firewall reaches MagiRack. */
  address: string
  commands: string
  /** Commands that take the program off again. */
  remove: string
  installed: boolean
  /** MagiRack has a newer program for the firewall. */
  outdated: boolean
}

/** One or more equal packets that the firewall blocked or allowed. */
export interface Packets {
  /** When the first one came, in microseconds. */
  time: number
  count: number
  blocked: boolean
  incoming: boolean
  /** Name of the network, or empty. */
  network: string
  device: string
  protocol: string
  source: string
  sourceName: string
  /** Zero for protocols without ports. */
  sourcePort: number
  target: string
  targetName: string
  targetPort: number
  rule: string
  ruleName: string
}

export type PacketAction = 'all' | 'blocked' | 'allowed'

export interface PacketQuery {
  /** Only older entries, in microseconds. */
  before?: number
  action: PacketAction
  search: string
  limit: number
}

/** The firewall log of the last day in numbers. */
export interface PacketTotals {
  /** Time of the first entry in microseconds, or zero. */
  since: number
  blocked: number
  allowed: number
  sourceCount: number
  /** What was blocked most, by sender and by what it was after. */
  sources: { address: string; name: string; count: number }[]
  targets: { protocol: string; port: number; count: number }[]
}

export type FirewallTopic = '' | 'internet' | 'devices' | 'vpn' | 'access' | 'power' | 'system'

export interface FirewallStatus {
  name: string
  version: string
  uptime: number
  cpu: number | null
  /** Internet traffic. */
  download: number | null
  upload: number | null
  blockedPerMinute: number | null
  /** Open connections and how many are possible. */
  states: number
  statesLimit: number
  /** New connections. */
  newPerMinute: number | null
  /** Null when pfSense does not share them. */
  memoryUsed: number | null
  memoryTotal: number | null
  diskUsed: number | null
  diskTotal: number | null
  networks: FirewallNetwork[]
  /** Known services that are running. With details these are all of them. */
  services: { name: string; description?: string; state: 'running' | 'failed' | 'off' }[]
  /** Null until the owner has installed the program that sends them. */
  details: FirewallDetails | null
  /** Set while the firewall cannot be reached. The other values are then the last known ones. */
  problem: Problem | null
}

/** A battery backup. Values that it does not have are null. */
export interface UpsStatus {
  name: string
  model: string
  /** What tells about it. */
  via: 'NUT' | 'pfSense'
  health: Health
  /** The state in a few words. */
  status: string
  /** The mains are gone, since the time in `since`. */
  onBattery: boolean
  since: number | null
  /** From 0 to 1. */
  charge: number | null
  load: number | null
  /** Seconds that the UPS expects its battery to last. */
  runtime: number | null
  /** What the devices take, in watts. */
  power: number | null
  /** Voltage of the mains. */
  voltage: number | null
  temperature: number | null
  /** Set while nothing is known. The other values are then the last known ones. */
  problem: Problem | null
}

/** A time without mains. */
export interface PowerCut {
  startedAt: number
  /** Null while the power is out. */
  endedAt: number | null
  /** The UPS was gone before the power came back. */
  off: boolean
}

/** Connection to NUT as the settings page shows it. */
/** Pictures of a watched page. Each one is the ID of an icon. */
export interface WebsiteIcons {
  /** The choice of the owner. */
  icon?: string
  /** What the page itself shows in a browser. */
  siteIcon?: string
}

/** A page that MagiRack opens every minute. */
export interface Website extends WebsiteIcons {
  id: number
  name: string
  /** Without its last part when that can have a secret. */
  address: string
  /** Set while it does not work. The other values are then old. */
  problem: Problem | null
  /** Milliseconds until it answered, or null before the first check. */
  delay: number | null
  /** Null for a page without encryption. */
  certificate: { ends: number; trusted: boolean; health: Health } | null
}

/** A watched page as the owner entered it. */
export interface SavedWebsite extends WebsiteIcons {
  id: number
  name: string
  url: string
}

export interface UpsInfo {
  connected: boolean
  address: string
  name: string
  model: string
  problem: Problem | null
}

/** Connection to the firewall or the switch as the settings page shows it. */
export interface SnmpInfo {
  connected: boolean
  address: string
  /** Community string to enter in the device. Empty while the connection works. */
  community: string
  name: string
  /** Version of pfSense or model of the switch. */
  version: string
  problem: Problem | null
}

export interface SwitchPort {
  number: number
  kind: 'copper' | 'fiber'
  /** In Mbit/s, zero when unknown, and null without a link. */
  speed: number | null
  /** What is connected, as far as anything is known about it. */
  device: string | null
  /** Device in the rack that the port leads to. */
  rack: DeviceId | ''
  /** Number of devices seen behind the port. */
  devices: number
  /** Whether the port is supplying PoE. Null when the switch does not tell. */
  powered: boolean | null
  /** Seen from the connected device. */
  received: number | null
  sent: number | null
}

export interface SwitchStatus {
  name: string
  model: string
  uptime: number
  ports: SwitchPort[]
  /** PoE power in watts. */
  powerUsed: number | null
  powerTotal: number | null
  /** Set while the switch cannot be reached. The other values are then the last known ones. */
  problem: Problem | null
}

export interface Attention {
  id: string
  /** ID of the server that it is about, or empty. */
  host: string
  level: 'warning' | 'failed'
  title: string
  /** Address of the matching page. */
  page: string
  /** When it was first noticed. */
  since: number
  /** Set while the owner does not want to hear about it. The time is zero when it is hidden until it is solved. */
  muted: { until: number } | null
}

/** Something that needed attention, from its start to its end. */
export interface PastAlert {
  id: number
  /** The `id` it has in the live data. */
  key: string
  /** Name of the server that it was about, or empty. */
  device: string
  level: 'warning' | 'failed'
  title: string
  page: string
  startedAt: number
  /** Null while it is still there. */
  endedAt: number | null
}

/** Services that messages can go to. */
export type AlertKind = 'ntfy' | 'email' | 'telegram' | 'discord' | 'gotify' | 'webhook'

export interface AlertTarget {
  id: string
  kind: AlertKind
  name: string
  /** Server or email address that the messages go to. The full address stays on the server, because it can be a secret. */
  place: string
  /** Leaves out warnings. */
  serious: boolean
  /** When the last message got through, or null. */
  sentAt: number | null
  /** Why the last message did not get through, or empty. */
  problem: string
}

/** What a service does not need is empty. The last three are for email. */
export type TargetForm = Pick<AlertTarget, 'kind' | 'name' | 'serious'> & Record<'address' | 'secret' | 'user' | 'from' | 'to', string>

export interface AlertOptions {
  /** Minutes that something has to last before there is a message. */
  wait: number
  /** Sends another message at the end. */
  solved: boolean
  /** Sends a message when an app has a newer version. */
  updates: boolean
  /** Hours without messages. The times are minutes since midnight. */
  quiet: { on: boolean; from: number; to: number; urgent: boolean; zone: string }
  /** Address of MagiRack that messages lead to, or empty. */
  link: string
}

/** What counts as a problem. Limits are in degrees Celsius and percent. */
export interface AlertRules {
  processor: number
  storage: number
  guestDisk: number
  stoppedGuests: boolean
  missingBackups: boolean
}

export interface AlertSettings {
  targets: AlertTarget[]
  /** Address that is called every minute. The place is empty while it is off. */
  heartbeat: { place: string; sentAt: number | null; problem: string }
  options: AlertOptions
  rules: AlertRules
}

/**
 * Recorded averages of a device. Values that were not known are left out. `recorded` is for how many seconds of the period
 * there are values.
 */
export type RecordedPoint = { time: number; recorded: number } & Partial<Record<string, number>>

export interface HistorySize {
  /** When the recording started, or zero. */
  since: number
  bytes: number
}

/** Device in the rack. There can be several servers, as in "server/1.pve". */
export type ServerId = `server/${string}`
/** The first NAS has no number, others are named like "nas/2". */
export type NasId = 'nas' | `nas/${number}`
/** There can be several, as in "docker/1". */
export type DockerId = `docker/${number}`
/** They tell the same about themselves, and no two of them have the same number. */
export type BoxId = NasId | DockerId
/** Devices that there can be only one of. */
export type NeighbourId = 'firewall' | 'switch' | 'ups'
export type DeviceId = ServerId | BoxId | NeighbourId

/** Names the owner gave to the devices next to the servers. Empty ones use the usual name. */
export type Signs = Record<NeighbourId, string>

/** What the owner wants to see at the top of the page. Empty parts stand for MagiRack. */
export interface Brand {
  name: string
  /** ID of an icon. */
  logo: string
}

/** Number of the rack for devices that are not in the first one. */
export type RackNumbers = Partial<Record<DeviceId, number>>

/** Changed names and places. Servers and places that are left out stay as they are. */
export type SignChanges = Signs & { servers: Record<string, string>; nas: Record<number, string>; racks: RackNumbers }

export interface Telemetry {
  time: number
  /** The Proxmox servers in the order of the rack. */
  hosts: HostStatus[]
  /** Every NAS in the order of the rack. */
  nasServers: NasStatus[]
  /** The servers with containers in the order of the rack. */
  dockers: NasStatus[]
  /** Null while no firewall is connected. */
  firewall: FirewallStatus | null
  /** Null while no switch is connected. */
  switch: SwitchStatus | null
  /** Null while no UPS is known. */
  ups: UpsStatus | null
  websites: Website[]
  /** Where the owner draws the line, for the scales. */
  limits: { processor: number }
  signs: Signs
  racks?: RackNumbers
  attention: Attention[]
}

/** Why there is no fresh data. */
export interface Problem {
  title: string
  since: number
  /** True when a server still has to be connected. */
  setup?: boolean
}

/** Connection to one Proxmox server, or to a whole cluster. */
export interface ConnectionInfo {
  id: number
  url: string
  tokenId: string
  fingerprint: string
  /** Name of the cluster, or empty. */
  cluster: string
  hosts: { id: string; name: string; version: string; problem: Problem | null }[]
  problem: Problem | null
}

/** Either the code from the setup commands, or the parts entered by hand. */
export type ConnectionForm = { code: string } | { address: string; tokenId: string; secret: string; fingerprint: string }

/** The same for TrueNAS. */
export type TrueNasForm = { code: string } | { address: string; user: string; key: string; fingerprint: string }

/** The same for Proxmox Backup Server. */
export type BackupServerForm = { code: string } | { address: string; tokenId: string; secret: string; fingerprint: string }

/** Whether the owner allows something beyond reading. */
export interface ControlInfo {
  enabled: boolean
  /** Has to be on before anything can be controlled. */
  twoFactor: boolean
  /** Commands for the NAS. Empty for Proxmox. */
  commands: string
  /** Where new backups go. */
  storage?: string
}

export interface TwoFactorState {
  enabled: boolean
  recoveryCodes: number
}

/** What an authenticator app needs. */
export interface TwoFactorSetup {
  secret: string
  /** Dark squares of the QR code, as the path of an SVG image of this size. */
  path: string
  size: number
}

export interface HistoryPoint {
  time: number
  cpu: number | null
  memoryUsed: number | null
  received: number | null
  sent: number | null
}

export interface Update {
  package: string
  title: string
  installed: string
  available: string
}

export interface BackupResult {
  taskId: string
  startedAt: number
  duration: number | null
  ok: boolean
  size: string
  error: string
}

export interface Backups {
  jobs: {
    id: string
    comment: string
    schedule: string
    storage: string
    enabled: boolean
    nextRun: number | null
  }[]
  guests: {
    key: string
    id: number
    name: string
    kind: Guest['kind']
    /** Whether a backup job covers the guest. */
    scheduled: boolean
    last: BackupResult | null
    lastSuccess: BackupResult | null
  }[]
}

/** The running version of MagiRack and what is known about newer ones. */
export interface ReleaseStatus {
  version: string
  automatic: boolean
  /** Null before the first check. */
  checkedAt: number | null
  problem: string
  available: { version: string; page: string; publishedAt: number | null } | null
  /** False when MagiRack has to be updated in another way, for example in a container image. */
  installable: boolean
  progress: { state: 'waiting' | 'installing' | 'done' | 'failed'; version: string; error: string } | null
}
