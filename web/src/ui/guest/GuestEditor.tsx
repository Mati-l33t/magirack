import { source } from '../../data/source'
import type { Guest } from '../../data/types'
import { ProfileEditor } from '../editor/ProfileEditor'

/** Lets the owner rename a guest and link to the apps inside it. */
export function GuestEditor({ guest, onDone }: { guest: Guest; onDone: () => void }) {
  const { key, name, proxmoxName, apps, address } = guest
  return (
    <ProfileEditor
      usualName={proxmoxName}
      keeper="Proxmox"
      profile={{ name: name === proxmoxName ? '' : name, apps }}
      suggest={() => ({ name: '', url: address ? `http://${address}:` : '', icon: '' })}
      save={(profile) => source.saveProfile(key, profile)}
      onDone={onDone}
    />
  )
}
