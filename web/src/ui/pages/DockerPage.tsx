import { useApp } from '../../state/app'
import { NasContext } from '../../state/nas'
import { isDocker } from '../../state/route'
import { NasPage } from './NasPage'

/** A Docker server has the same pages as the NAS, only for other things. */
export function DockerPage() {
  const id = useApp((state) => state.selected)
  if (!id || !isDocker(id)) return null
  return (
    <NasContext key={id} value={id}>
      <NasPage />
    </NasContext>
  )
}
