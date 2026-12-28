import { source } from '../../../data/source'
import type { Container, Machine, NasItem } from '../../../data/types'
import { isNas } from '../../../state/route'
import { ProfileEditor } from '../../editor/ProfileEditor'
import { fallbackOf, iconOf, isContainer, nameOf, usualIconOf } from './nasItem'

interface NasItemEditorProps {
  item: NasItem
  entry: Container | Machine
  onDone: () => void
}

/** Lets the owner choose the name, the icon and the links of a container or machine. */
export function NasItemEditor({ item, entry, onDone }: NasItemEditorProps) {
  const links = isContainer(entry) ? entry.links : []
  const ports = links.map(({ port }) => port).join(', ')
  return (
    <ProfileEditor
      usualName={entry.name}
      keeper={isContainer(entry) ? 'Docker' : isNas(item.server) ? 'The NAS' : 'The server'}
      profile={{ name: entry.title ?? '', icon: entry.ownIcon, apps: entry.apps ?? [] }}
      usualIcon={usualIconOf(entry)}
      fallback={fallbackOf(entry)}
      suggest={(count) => ({ name: count === 0 ? nameOf(entry) : '', url: (links[count] ?? links[0])?.url ?? '', icon: count === 0 ? iconOf(entry) : '' })}
      hint={ports && `Until you add one, MagiRack links to the open ${links.length === 1 ? 'port' : 'ports'} ${ports}.`}
      save={(profile) => source.saveNasProfile(item, profile)}
      onDone={onDone}
    />
  )
}
