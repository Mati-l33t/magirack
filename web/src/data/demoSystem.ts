import { sampleDemo } from './demo'
import { pastTasks } from './demoTasks'
import type { HostTask, SystemInfo } from './types'

const DAY = 86_400
const GIB = 1024 ** 3

export function hostTasks(id: string, now: number): HostTask[] {
  return (sampleDemo(now).hosts.find((host) => host.id === id)?.guests ?? [])
    .flatMap((guest) => pastTasks(guest, now).map((task) => ({ ...task, id: `${guest.key}-${task.id}`, subject: guest.name })))
    .sort((a, b) => b.startedAt - a.startedAt)
}

const MESSAGES = [
  'systemd[1]: Started session of user root.',
  'pvedaemon[1432]: <root@pam> successful auth for user root@pam',
  'kernel: vmbr0: port 7(veth104i0) entered forwarding state',
  'pvescheduler[2210]: starting backup of guest 101',
  'smartd[988]: Device: /dev/sda, SMART Usage Attribute: 194 Temperature_Celsius changed from 66 to 67',
  'chronyd[1102]: Selected source 192.0.2.1',
  'systemd[1]: Finished Daily package upgrade and clean activities.',
  'pvestatd[1398]: status update time (5.214 seconds)',
]

export function journalLines(host: string, now: number) {
  return Array.from({ length: 120 }, (_, index) => {
    const time = new Date((now - (120 - index) * 47) * 1000)
    const stamp = time.toLocaleString('en-US', { month: 'short', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })
    return `${stamp.replace(',', '')} ${host} ${MESSAGES[(index * 5) % MESSAGES.length]}`
  })
}

export const demoSystem = (now: number): SystemInfo => ({
  kernel: '6.17.4-1-pve',
  boot: 'UEFI',
  sockets: 2,
  cores: 12,
  threads: 24,
  load: [2.4, 2.1, 1.9],
  swapUsed: 0.3 * GIB,
  swapTotal: 8 * GIB,
  rootUsed: 31 * GIB,
  rootTotal: 94 * GIB,
  timeZone: 'Europe/Helsinki',
  nameServers: ['192.0.2.1'],
  services: [
    { name: 'pvedaemon', description: 'PVE API Daemon', state: 'running' },
    { name: 'pveproxy', description: 'PVE API Proxy Server', state: 'running' },
    { name: 'pvescheduler', description: 'Proxmox VE scheduler', state: 'running' },
    { name: 'pvestatd', description: 'PVE Status Daemon', state: 'running' },
    { name: 'sshd', description: 'OpenBSD Secure Shell server', state: 'running' },
    { name: 'corosync', description: 'Corosync Cluster Engine', state: 'off' },
  ],
  interfaces: [
    { name: 'vmbr0', type: 'bridge', active: true, addresses: ['192.0.2.10/24'], gateway: '192.0.2.1', ports: ['enp3s0f0'], comment: '' },
    { name: 'enp3s0f0', type: 'eth', active: true, addresses: [], gateway: '', ports: [], comment: '' },
    { name: 'enp3s0f1', type: 'eth', active: false, addresses: [], gateway: '', ports: [], comment: '' },
  ],
  certificates: [
    { file: 'pve-ssl.pem', issuer: '', expiresAt: now + 512 * DAY },
    { file: 'pve-root-ca.pem', issuer: '', expiresAt: now + 3400 * DAY },
  ],
  devices: [
    { id: '0000:03:00.0', kind: 'Network', name: 'Dual-port Gigabit Ethernet', vendor: 'Example' },
    { id: '0000:05:00.0', kind: 'Storage', name: 'SAS controller', vendor: 'Example' },
  ],
})
