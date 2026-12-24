import type { LogLine, LogQuery, NasStop } from './types'

const DAY = 86_400
/** Seconds between two ordinary lines. */
const PACE = 53
/** The demo has a log of this many seconds. */
const REACH = 5 * DAY
/** It froze at the time of the alert about it. */
const STOPPED = Date.now() / 1000 - 2.6 * DAY
const BACK = STOPPED + 540

/** How far the memory filled up before the freeze, from 0 to 1. */
export const demoStrain = (time: number) => (time > STOPPED + 60 || time < STOPPED - 600 ? 0 : Math.min(1, (time - STOPPED + 600) / 540))

type Entry = [source: string, text: string, level?: number]

const ORDINARY: Entry[] = [
  ['CRON', '(root) CMD (/usr/sbin/omv-mkrrdgraph >/dev/null 2>&1)'],
  ['smartd', 'Device: /dev/sdc [SAT], SMART Usage Attribute: 194 Temperature_Celsius changed from 64 to 63'],
  ['smbd', 'connect to service media initially as user living-room'],
  ['systemd', 'Started session-412.scope - Session 412 of User magirack.'],
  ['dockerd', 'level=info msg="ignoring event" container=4f1c9a topic=/tasks/delete'],
  ['chronyd', 'Selected source 192.0.2.1'],
  ['systemd', 'Finished logrotate.service - Rotate log files.'],
  ['monit', "'filesystem_media' space usage 74.0% matches resource limit [space usage > 70.0%]", 4],
  ['rpc.mountd', 'authenticated mount request from 192.0.2.10:883 for /export/backup'],
  ['kernel', 'docker0: port 3(veth7d2b1c) entered forwarding state'],
  ['smartd', 'Device: /dev/sdg [SAT], 1 Currently unreadable (pending) sectors', 3],
]

/** Lines around the freeze, by seconds from it. */
const LAST: [offset: number, ...Entry][] = [
  [-94, 'monit', "'nas' mem usage of 91.4% matches resource limit [mem usage > 90.0%]", 4],
  [-61, 'monit', "'nas' loadavg (1min) of 18.2 matches resource limit [loadavg (1min) > 16.0]", 4],
  [-33, 'systemd-journald', 'Under memory pressure, flushing caches.'],
  [-19, 'kernel', 'photo-scanner invoked oom-killer: gfp_mask=0x140cca(GFP_HIGHUSER_MOVABLE), order=0, oom_score_adj=0', 4],
  [-18.6, 'kernel', 'Out of memory: Killed process 28114 (photo-scanner) total-vm:21483020kB, anon-rss:19822144kB', 3],
  [-7, 'kernel', 'Out of memory: Killed process 28391 (photo-scanner) total-vm:20117768kB, anon-rss:19244032kB', 3],
  [-1, 'kernel', 'INFO: task jbd2/md0-8:612 blocked for more than 120 seconds.', 3],
  [540, 'kernel', 'Linux version 6.12.57+deb13-amd64 (gcc-14 (Debian 14.2.0-19) 14.2.0) #1 SMP PREEMPT_DYNAMIC', 5],
  [541, 'kernel', 'EXT4-fs (md0): recovery complete'],
  [543, 'systemd', 'Started docker.service - Docker Application Container Engine.'],
]

const line = (seconds: number, [source, text, level = 6]: Entry): LogLine => ({ time: Math.round(seconds * 1e6), level, source, text })

const FREEZE = LAST.map(([offset, ...entry]) => line(STOPPED + offset, entry))

function ordinaryLine(index: number) {
  const seconds = index * PACE + ((index * 7919) % 41)
  return seconds > STOPPED - 100 && seconds < BACK + 5 ? null : line(seconds, ORDINARY[(index * 7) % ORDINARY.length])
}

export function demoLog({ before = Infinity, level, search, limit }: LogQuery, now: number): LogLine[] {
  const end = Math.min(before, now * 1e6)
  const wanted = search.trim().toLowerCase()
  const matches = (entry: LogLine | null): entry is LogLine =>
    entry !== null && entry.time < end && entry.level <= level && `${entry.source} ${entry.text}`.toLowerCase().includes(wanted)
  const found = FREEZE.filter(matches)
  const last = Math.floor(end / 1e6 / PACE)
  for (let index = last; index > last - REACH / PACE && found.length < limit + FREEZE.length; index--) {
    const entry = ordinaryLine(index)
    if (matches(entry)) found.push(entry)
  }
  return found.sort((a, b) => a.time - b.time).slice(-limit)
}

export const demoStops = (now: number): NasStop[] =>
  [
    {
      id: 1,
      stoppedAt: STOPPED,
      backAt: BACK,
      clean: false,
      signs: [
        { title: 'The memory was full', hint: 'Find out which container or VM needs so much, and give it a limit.', count: 3, line: FREEZE[5] },
        {
          title: 'Programs waited for a disk or the network',
          hint: 'Often a slow or broken disk, or a network share that is gone.',
          count: 1,
          line: FREEZE[6],
        },
      ],
    },
  ].filter(({ backAt }) => backAt < now)
