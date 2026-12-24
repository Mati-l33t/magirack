import type { FirewallDetails, FirewallTopic, LogLine, LogQuery, PacketQuery, Packets, PacketTotals } from './types'
import { wave } from './wave'

const MINUTE = 60
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

const opened = Date.now() / 1000
const OWN = '198.51.100.24'

export function demoDetails(time: number, download: number): FirewallDetails {
  // A busy line answers a little later.
  const delay = 7.4 + wave(time, 240, 45) * 3 + (download / 632) * 9
  return {
    time: time - (time % 3),
    silent: false,
    gateways: [
      { name: 'WAN_DHCP', network: 'WAN', address: '198.51.100.1', monitor: '1.1.1.1', default: true, health: 'ok', status: 'Online', delay, loss: 0 },
      {
        name: 'OFFICE_VPNV4',
        network: 'OFFICE',
        address: '10.9.0.1',
        monitor: '10.9.0.1',
        default: false,
        health: 'ok',
        status: 'Online',
        delay: 21 + wave(time, 241, 60) * 6,
        loss: 0,
      },
    ],
    dynamicNames: [
      { host: 'home.example.org', provider: 'cloudflare', address: OWN, current: OWN, updated: opened - 6.2 * DAY, health: 'ok', status: 'Up to date' },
      { host: 'vpn.example.net', provider: 'noip-free', address: OWN, current: OWN, updated: opened - 6.2 * DAY, health: 'ok', status: 'Up to date' },
      ...['files', 'photos', 'status', 'music', 'git', 'wiki'].map((name) => ({
        host: `${name}.example.org`, provider: 'cloudflare', address: OWN, current: OWN, updated: opened - 6.2 * DAY, health: 'ok' as const, status: 'Up to date',
      })),
      { host: 'old.example.net', provider: 'noip-free', address: '198.51.100.7', current: OWN, updated: opened - 160 * DAY, health: 'warning', status: 'Old address' },
    ],
    tunnels: [
      {
        kind: 'OpenVPN',
        name: 'Phones',
        serves: true,
        peers: [
          { name: 'anna', from: '203.0.113.77:51820', address: '10.8.0.2', connected: true, since: opened - 1.4 * HOUR, seen: 0, received: 48e6, sent: 612e6 },
          { name: 'tablet', from: '203.0.113.140:40112', address: '10.8.0.3', connected: true, since: opened - 11 * MINUTE, seen: 0, received: 2.1e6, sent: 17e6 },
        ],
      },
      {
        kind: 'OpenVPN',
        name: 'Office',
        serves: false,
        peers: [{ name: '', from: '203.0.113.8', address: '10.9.0.2', connected: true, since: opened - 6.2 * DAY, seen: 0, received: 8.4e9, sent: 1.9e9 }],
      },
    ],
    temperature: 46 + wave(time, 242, 200) * 9,
    notices: [],
    newVersion: '',
    checked: opened - 3 * HOUR,
    waiting: false,
    unclean: false,
  }
}

const SCANNERS = ['203.0.113.99', '203.0.113.23', '198.51.100.201', '203.0.113.7', '198.51.100.140', '203.0.113.212']
const WANTED: [port: number, protocol: string][] = [[23, 'tcp'], [22, 'tcp'], [3389, 'tcp'], [23, 'tcp'], [445, 'tcp'], [5060, 'udp'], [8080, 'tcp'], [23, 'tcp'], [1433, 'tcp']]
/** Seconds between two entries. */
const PACE = 3
const REACH = 26 * HOUR

const DENY = { rule: '1000000103', ruleName: 'Default deny rule IPv4' }

/** An entry that is always the same for its number. */
function packetsAt(index: number): Packets {
  const chance = (index * 7919) % 100
  const time = (index * PACE + (chance % 3)) * 1e6
  const [targetPort, protocol] = WANTED[(index * 5) % WANTED.length]
  const sourcePort = 32_768 + ((index * 104_729) % 28_000)
  const internet = { time, incoming: true, device: 'igb0', network: 'WAN', sourceName: '', targetName: 'pfSense', target: OWN, sourcePort }
  if (chance < 62) {
    const source = SCANNERS[(index * index) % SCANNERS.length]
    return { ...internet, ...DENY, count: chance < 9 ? 2 + (chance % 7) : 1, blocked: true, protocol, source, targetPort }
  }
  if (chance < 70) {
    const listed = { rule: '1770008930', ruleName: 'pfB_PRI1_v4 auto rule' }
    return { ...internet, ...listed, count: 1, blocked: true, protocol: 'tcp', source: SCANNERS[index % 2], targetPort: 443 }
  }
  const home = { time, incoming: true, sourcePort }
  if (chance < 82) {
    const camera = 1 + (index % 6)
    const names = { source: `10.30.0.${100 + camera}`, sourceName: `camera-${camera}`, target: '203.0.113.60', targetName: '' }
    return { ...home, ...names, device: 'igb1.30', network: 'CAMERAS', count: 3, blocked: true, protocol: 'udp', targetPort: 32_100, rule: '1650000001', ruleName: 'Cameras stay at home' }
  }
  const names = { source: '192.0.2.101', sourceName: 'laptop-anna', target: '1.1.1.1', targetName: '' }
  return { ...home, ...names, device: 'igb1', network: 'LAN', count: 1, blocked: false, protocol: 'tcp', targetPort: 443, rule: '0100000101', ruleName: 'Default allow LAN to any rule' }
}

function* newestPackets(end: number) {
  const last = Math.floor(end / PACE)
  for (let index = last; index > last - REACH / PACE; index--) yield packetsAt(index)
}

export function demoPackets({ before = Infinity, action, search, limit }: PacketQuery, now: number): Packets[] {
  const wanted = search.trim().toLowerCase()
  const found: Packets[] = []
  for (const entry of newestPackets(now)) {
    if (found.length >= limit) break
    if (entry.time > now * 1e6 || entry.time >= before || (action !== 'all' && entry.blocked !== (action === 'blocked'))) continue
    const { source, sourceName, target, targetName, targetPort, protocol, network, ruleName } = entry
    if ([source, sourceName, target, targetName, targetPort, protocol, network, ruleName].join(' ').toLowerCase().includes(wanted)) found.push(entry)
  }
  return found
}

export function demoPacketTotals(now: number): PacketTotals {
  const sources = new Map<string, PacketTotals['sources'][number]>()
  const targets = new Map<string, PacketTotals['targets'][number]>()
  let blocked = 0
  let allowed = 0
  for (const entry of newestPackets(now)) {
    if (entry.time < (now - DAY) * 1e6) break
    if (!entry.blocked) {
      allowed += entry.count
      continue
    }
    blocked += entry.count
    const source = sources.get(entry.source) ?? { address: entry.source, name: entry.sourceName, count: 0 }
    sources.set(entry.source, { ...source, count: source.count + entry.count })
    const port = `${entry.protocol} ${entry.targetPort}`
    const target = targets.get(port) ?? { protocol: entry.protocol, port: entry.targetPort, count: 0 }
    targets.set(port, { ...target, count: target.count + entry.count })
  }
  const most = <T extends { count: number }>(list: Map<string, T>) => [...list.values()].sort((a, b) => b.count - a.count).slice(0, 8)
  return { since: (now - DAY) * 1e6, blocked, allowed, sourceCount: sources.size, sources: most(sources), targets: most(targets) }
}

type Entry = [topic: FirewallTopic, source: string, text: string, level?: number]

const LINES: Entry[] = [
  ['devices', 'dhcpd', 'DHCPACK on 192.0.2.103 to 02:00:5e:10:00:98 (living-room-tv) via igb1'],
  ['internet', 'unbound', '[7114:0] info: generate keytag query _ta-4f66. NULL IN'],
  ['access', 'php-fpm', "/index.php: Successful login for user 'admin' from: 192.0.2.101 (Local Database)", 5],
  ['vpn', 'openvpn', 'anna/203.0.113.77:51820 MULTI_sva: pool returned IPv4=10.8.0.2, IPv6=(Not enabled)'],
  ['devices', 'dhcpd', 'DHCPREQUEST for 10.20.0.102 from 02:00:5e:10:00:9b via igb1.20'],
  ['internet', 'dpinger', 'WAN_DHCP 1.1.1.1: Alarm latency 214310us stddev 88120us loss 24%', 4],
  ['internet', 'dpinger', 'WAN_DHCP 1.1.1.1: Clear latency 9120us stddev 1840us loss 4%'],
  ['system', 'php_pfb', '[pfBlockerNG] filterlog daemon started'],
  ['access', 'sshd', 'Connection closed by invalid user test 192.0.2.140 port 55310 [preauth]', 4],
  ['devices', 'dhcpd', 'DHCPACK on 192.0.2.101 to 02:00:5e:10:00:96 (laptop-anna) via igb1'],
  ['vpn', 'openvpn', 'tablet/203.0.113.140:40112 TLS Error: local/remote TLS keys are out of sync', 3],
  ['system', 'kernel', 'igb1: link state changed to UP'],
  ['internet', 'php-fpm', '/rc.dyndns.update: phpDynDNS (home.example.org): No change in my IP address and/or 25 days has not passed.'],
]
const LINE_PACE = 171
const LOG_REACH = 14 * DAY

export function demoFirewallLog({ before = Infinity, level, search, limit }: LogQuery, topic: FirewallTopic, now: number): LogLine[] {
  const wanted = search.trim().toLowerCase()
  const end = Math.min(before / 1e6, now)
  const last = Math.floor(end / LINE_PACE)
  const found: LogLine[] = []
  for (let index = last; index > last - LOG_REACH / LINE_PACE && found.length < limit; index--) {
    const seconds = index * LINE_PACE + ((index * 7919) % 160)
    const [about, source, text, serious = 6] = LINES[(index * 5) % LINES.length]
    if (seconds < end && serious <= level && (topic === '' || topic === about) && `${source} ${text}`.toLowerCase().includes(wanted)) {
      found.push({ time: seconds * 1e6, level: serious, source, text })
    }
  }
  return found.reverse()
}
