import type { CSSProperties, ReactNode, SyntheticEvent } from 'react'
import type { Container, FileSystem, HostStatus, NasDisk } from '../../data/types'
import { guestPage, openNasItem, openPage } from '../../state/route'
import { useAttention } from '../../state/useAttention'
import { degrees, percent } from '../format'
import { Meter } from '../Meter'
import { nameOf } from '../pages/nas/nasItem'

/** Many owners add the address to the name. A tile is too small for both. */
const shortName = (name: string) => name.replace(/[-_\s(]+\d{1,3}(\.\d{1,3}){3}\)?$/, '')

/** Lets the tooltip of a tile near a side grow towards the middle, so that it stays on the page. */
function turnTooltip({ target, currentTarget }: SyntheticEvent<HTMLElement>) {
  const tile = target instanceof Element ? target.closest<HTMLElement>('[data-tip]') : null
  if (!tile) return
  const list = currentTarget.getBoundingClientRect()
  const box = tile.getBoundingClientRect()
  const position = (box.left + box.width / 2 - list.left) / list.width
  tile.dataset.side = position < 0.35 ? 'left' : position > 0.65 ? 'right' : 'middle'
}

function Tiles({ kind, style, children }: { kind: string; style?: CSSProperties; children: ReactNode }) {
  return (
    <ul className={`tiles ${kind}`} style={style} onPointerOver={turnTooltip} onFocus={turnTooltip}>
      {children}
    </ul>
  )
}

/** VMs and containers of a server. The line at the bottom of a tile shows how busy it is. */
export function GuestTiles({ host: { id: host, guests } }: { host: HostStatus }) {
  const attention = useAttention()
  const levels = new Map(attention.map(({ page, level }) => [page, level]))
  return (
    <Tiles kind="guests">
      {guests.map(({ key, id, name, running, cpu }) => {
        const page = guestPage(host, id)
        return (
          <li key={key}>
            <button
              type="button"
              className="tile"
              data-state={levels.get(page) ?? (running ? 'ok' : 'off')}
              data-tip={name}
              aria-label={`${name}, ${running ? 'running' : 'off'}`}
              style={{ '--load': running ? Math.min(1, cpu) : 0 } as CSSProperties}
              onClick={(event) => {
                event.stopPropagation()
                openPage(page)
              }}
            >
              <span>{shortName(name)}</span>
            </button>
          </li>
        )
      })}
    </Tiles>
  )
}

/** Splits the disks into rows of the same length where possible. */
const diskRows = (disks: number) => (disks <= 6 ? 1 : disks <= 16 ? 2 : 3)

/** The same limits at which the storage page and the warnings call something full. */
const FULL = { warning: 0.85, failed: 0.95 }
const fillLevel = (share: number) => (share >= FULL.failed ? 'failed' : share >= FULL.warning ? 'warning' : 'ok')

/** Tells whether a file system is on a disk of its own, so that both are equally full. */
const hasOwnDisk = (name: string, disks: NasDisk[]) => disks.filter(({ use }) => use === name).length === 1

/** Disks as gauges of their used space. */
export function DiskTiles({ disks }: { disks: NasDisk[] }) {
  const rows = diskRows(disks.length)
  return (
    <Tiles kind="disks" style={{ '--rows': rows, '--columns': Math.ceil(disks.length / rows) } as CSSProperties}>
      {disks.map(({ id, use, health, temperature, note, used, capacity }) => {
        const share = used === undefined || capacity === 0 ? null : used / capacity
        const tip = [id, use, share !== null && `${percent(share)} full`, note].filter(Boolean).join(', ')
        return (
          <li
            key={id}
            className="disk"
            data-health={health}
            data-fill={share === null ? undefined : fillLevel(share)}
            data-tip={tip}
            style={{ '--share': share ?? 0 } as CSSProperties}
          >
            <span className="disk-name">{use && hasOwnDisk(use, disks) ? use : id}</span>
            {share !== null && <strong>{percent(share)}</strong>}
            {temperature !== null && <span className="disk-heat">{degrees(temperature)}</span>}
          </li>
        )
      })}
    </Tiles>
  )
}

/** How full the file systems are that the disks do not show already, such as those on several disks. */
export function FileSystems({ systems, disks }: { systems: FileSystem[]; disks: NasDisk[] }) {
  const others = systems.filter(({ name }) => !hasOwnDisk(name, disks))
  if (others.length === 0) return null
  return (
    <div className="file-systems">
      {others.map(({ name, used, capacity }) => (
        <Meter key={name} label={name} value={percent(used / (capacity || 1))} ratio={used / (capacity || 1)} limits={[FULL.warning, FULL.failed]} />
      ))}
    </div>
  )
}

/** Containers of the NAS, or of the Docker server with this number. There they count as much as the VMs of Proxmox. */
export function ContainerTiles({ server, containers }: { server: number; containers: Container[] }) {
  return (
    <Tiles kind={server === 0 ? 'containers' : 'guests'}>
      {containers.map((container) => ({ ...container, shown: nameOf(container) })).map(({ id, name, shown, running, health, cpu }) => (
        <li key={id}>
          <button
            type="button"
            className="tile"
            data-state={!running ? 'off' : health === 'failed' || health === 'warning' ? health : 'ok'}
            data-tip={shown}
            aria-label={`${shown}, ${running ? 'running' : 'off'}`}
            style={{ '--load': Math.min(1, cpu ?? 0) } as CSSProperties}
            onClick={(event) => {
              event.stopPropagation()
              openNasItem({ server, kind: 'container', name })
            }}
          >
            <span>{shown}</span>
          </button>
        </li>
      ))}
    </Tiles>
  )
}
