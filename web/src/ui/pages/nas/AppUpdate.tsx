import type { Container } from '../../../data/types'
import { TRUENAS, useNasSystem } from '../../../state/nas'
import { date } from '../../format'
import { UpdateIcon } from '../../icons'

/** Tells about a newer version of a container and how to get it. */
export function AppUpdate({ container }: { container: Container }) {
  const { update, version, created, project, notes } = container
  const system = useNasSystem()
  if (!update) return null
  const title = update.rebuild ? 'There is a newer build of this version' : update.version ? `Version ${update.version} is available` : 'There is a newer version'
  const current = [version && !update.rebuild && `You use ${version}`, created && `yours was built on ${date(created)}`].filter(Boolean).join(', ')
  const again = project ? `start the Compose project “${project}” again` : 'create the container again'
  return (
    <div className="card app-update" data-quiet={update.rebuild}>
      <UpdateIcon />
      <div>
        <h4>{title}</h4>
        {current && <p>{current.charAt(0).toUpperCase() + current.slice(1)}.</p>}
        <p>
          {system === TRUENAS
            ? 'You can install it in TrueNAS under Apps.'
            : `To update, ${update.tag ? `change the tag of the image to ${update.tag}` : 'pull the image'} and ${again}.`}
        </p>
      </div>
      {notes && (
        <a className="button" href={notes} target="_blank" rel="noopener noreferrer">
          What’s new
        </a>
      )}
    </div>
  )
}
