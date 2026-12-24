import type { App, Container, Machine } from '../../../data/types'

export const isContainer = (entry: Container | Machine): entry is Container => 'image' in entry

/** The name that the owner chose, or the usual one. */
export const nameOf = ({ title, name }: Container | Machine) => title || name

export const usualIconOf = (entry: Container | Machine) => (isContainer(entry) ? entry.icon : '')
export const iconOf = (entry: Container | Machine) => entry.ownIcon || usualIconOf(entry)
export const fallbackOf = (entry: Container | Machine) => (isContainer(entry) ? 'container' : 'machine')

/** Same versions that were only built once more do not count as an update. */
export const newerOf = ({ update }: Container) => (update && !update.rebuild ? update : null)

/** Links that the owner added. Without any, a container has one for each open port. */
export function appsOf(entry: Container | Machine): App[] {
  if (entry.apps?.length) return entry.apps
  return isContainer(entry) ? entry.links.map(({ port, url }) => ({ name: `Port ${port}`, url, icon: iconOf(entry) })) : []
}
