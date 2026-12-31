import type { Guest, RunningBackup } from '../data/types'

/** Estimates never reach the end, because the backup decides itself when it is done. */
const MOST = 0.95

export interface BackupProgress {
  /** From 0 to 1, or null when nobody can tell. */
  ratio: number | null
  /** Goes by the time of the last backup. */
  estimated: boolean
  elapsed: number
  /** Seconds until the end, or null when nobody can tell. */
  left: number | null
}

/** How far a backup is. Proxmox tells nothing for containers, so there the last backup has to help. */
export function progressOf(kind: Guest['kind'], { waiting, startedAt, progress, usual }: RunningBackup, time: number): BackupProgress {
  const elapsed = Math.max(0, time - startedAt)
  if (progress !== null) return { ratio: progress, estimated: false, elapsed, left: null }
  // A virtual machine tells it after a few seconds, and a guess until then would jump.
  if (kind === 'vm' || waiting || !usual || elapsed >= usual) return { ratio: null, estimated: false, elapsed, left: null }
  return { ratio: Math.min(elapsed / usual, MOST), estimated: true, elapsed, left: usual - elapsed }
}
