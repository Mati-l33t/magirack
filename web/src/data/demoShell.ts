import type { Guest } from './types'

const megabytes = (bytes: number) => `${Math.round(bytes / 1024 ** 2)}M`.padStart(8)
const gigabytes = (bytes: number) => `${Math.round(bytes / 1024 ** 3)}G`.padStart(4)

/** Answers a handful of commands so the console can be tried without a server. */
export function runDemoCommand(line: string, guest: Guest): string[] {
  const [command, ...args] = line.trim().split(/\s+/)
  const days = Math.floor(guest.uptime / 86_400)
  const diskUsed = guest.diskUsed ?? 0
  switch (command) {
    case '':
      return []
    case 'help':
      return ['Demo console. Try: uptime, free, df, ip, ps, hostname, journalctl, clear']
    case 'hostname':
      return [guest.name]
    case 'whoami':
      return ['root']
    case 'uptime':
      return [` up ${days} days,  1 user,  load average: ${[1, 0.9, 0.8].map((part) => (guest.cpu * guest.cores * part).toFixed(2)).join(', ')}`]
    case 'free':
      return [
        '               total        used        free',
        `Mem:        ${megabytes(guest.memoryTotal)}    ${megabytes(guest.memoryUsed)}    ${megabytes(guest.memoryTotal - guest.memoryUsed)}`,
      ]
    case 'df':
      return [
        'Filesystem      Size  Used  Use%  Mounted on',
        `/dev/root       ${gigabytes(guest.diskTotal)}  ${gigabytes(diskUsed)}  ${`${Math.round((diskUsed / guest.diskTotal) * 100)}%`.padStart(4)}  /`,
      ]
    case 'ip':
      return ['1: lo: <LOOPBACK,UP>', '    inet 127.0.0.1/8', '2: eth0: <BROADCAST,UP>', `    inet ${guest.address}/24`]
    case 'ps':
      return ['    PID TTY          TIME CMD', '      1 ?        00:00:04 systemd', `    214 ?        00:12:31 ${guest.name}`, '    388 pts/0    00:00:00 bash']
    case 'journalctl':
      return [
        `systemd[1]: Started ${guest.name}.service.`,
        `${guest.name}[214]: listening on ${guest.address}`,
        `${guest.name}[214]: health check passed`,
        'systemd[1]: Finished daily package list update.',
      ]
    default:
      return [`bash: ${[command, ...args][0]}: command not found`]
  }
}
