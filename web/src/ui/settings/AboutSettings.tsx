import { useState } from 'react'
import { isDemo, source } from '../../data/source'
import type { ReleaseStatus } from '../../data/types'
import { isInstalling, useRelease } from '../../state/release'
import { Brand } from '../Brand'
import { ago, bytes, date } from '../format'
import { GlobeIcon } from '../icons'
import { useIsOwner } from '../../state/session'
import { useRequest } from '../../state/useRequest'
import { Setting } from './Setting'

const WEBSITE = 'https://magicbymati.dev/'

const sentence = (text: string) => text[0].toUpperCase() + text.slice(1)

/** Title and text for every situation except a running update. */
function describe({ version, available, installable, checkedAt, problem, progress }: ReleaseStatus): [title: string, text: string] {
  if (available) {
    const how = installable ? 'MagiRack restarts for a few seconds.' : 'Update it the same way you installed it.'
    return [`MagiRack ${available.version} is available`, `${how} Your settings stay as they are.`]
  }
  if (checkedAt && problem) return ['Updates', `${sentence(problem)}. Checked ${ago(checkedAt)}.`]
  if (checkedAt) return ['No newer version found', `Checked ${ago(checkedAt)}.`]
  if (progress?.state === 'done' && progress.version === version) return [`Updated to ${version}`, 'Everything is back up and running.']
  return ['Updates', 'MagiRack has not looked for a newer version yet.']
}

function UpdateCard() {
  const { status, checking, error, check, install } = useRelease()
  const installing = useRelease(isInstalling)
  if (!status) return null
  const { available, installable, progress } = status
  if (installing) {
    return (
      <div className="card update" role="status">
        <h4>Updating to MagiRack {progress?.version}</h4>
        <p>This takes a moment. The page comes back by itself.</p>
        <div className="update-bar" />
      </div>
    )
  }

  const [title, text] = describe(status)
  const failure = available && progress?.state === 'failed' ? progress.error : null
  const problem = error ?? failure
  return (
    <div className="card update">
      <h4>{title}</h4>
      <p>{text}</p>
      {problem && (
        <p className="problem" role="alert">
          {sentence(problem)}
        </p>
      )}
      <div className="connection-actions">
        {available && installable && (
          <button type="button" className="button primary" onClick={install}>
            {failure ? 'Try again' : 'Update now'}
          </button>
        )}
        {available?.page && (
          <a className="button" href={available.page} target="_blank" rel="noopener noreferrer">
            What’s new
          </a>
        )}
        {!available && (
          <button type="button" className="button" disabled={checking} onClick={check}>
            {checking ? 'Checking' : 'Check now'}
          </button>
        )}
      </div>
    </div>
  )
}

function AutomaticCheck() {
  const automatic = useRelease((state) => state.status?.automatic)
  const setAutomatic = useRelease((state) => state.setAutomatic)
  if (automatic === undefined) return null
  return (
    <Setting title="Look for updates automatically" detail="Asks GitHub twice a day and tells you when there is a new version.">
      <label className="toggle">
        <span className="visually-hidden">Look for updates automatically</span>
        <input type="checkbox" role="switch" checked={automatic} onChange={(event) => setAutomatic(event.target.checked)} />
      </label>
    </Setting>
  )
}

const CHECKING_SECONDS = 3

function AppUpdates() {
  const [change, setChange] = useState(0)
  const { data } = useRequest(`image updates ${change}`, source.imageUpdates, CHECKING_SECONDS)
  const [error, setError] = useState<string | null>(null)
  const run = (work: Promise<void>) => {
    setError(null)
    work.then(() => setChange((count) => count + 1)).catch((problem: Error) => setError(problem.message))
  }
  if (!data) return null
  const { automatic, checking, images, checkedAt, silent } = data
  const detail = [
    `${images} ${images === 1 ? 'image' : 'images'} from your NAS.`,
    data.private.length > 0 && `Not public, so nothing is known: ${data.private.join(', ')}.`,
    silent.length > 0 && `No answer yet, MagiRack tries again: ${silent.join(', ')}.`,
  ]
  return (
    <>
      <Setting
        title="Look for updates of your Docker apps"
        detail="Asks the registry of each image twice a day, for example Docker Hub. It gets the name of the image and nothing else."
      >
        <label className="toggle">
          <span className="visually-hidden">Look for updates of your Docker apps</span>
          <input type="checkbox" role="switch" checked={automatic} onChange={(event) => run(source.setImageUpdates(event.target.checked))} />
        </label>
      </Setting>
      {automatic && images > 0 && (
        <Setting
          title={checking ? 'Checking' : checkedAt ? `Apps checked ${ago(checkedAt)}` : 'Apps not checked yet'}
          detail={detail.filter(Boolean).join(' ')}
        >
          <button type="button" className="button" disabled={checking} onClick={() => run(source.checkImages())}>
            Check now
          </button>
        </Setting>
      )}
      {error && (
        <p className="problem" role="alert">
          {error}
        </p>
      )}
    </>
  )
}

function History() {
  const { data } = useRequest('history size', source.historySize)
  if (!data?.since) return null
  return (
    <Setting
      title="History"
      detail={`Recorded since ${date(data.since)}. It uses ${bytes(data.bytes)}. Details are kept for a month and averages for two years.`}
    >
      {null}
    </Setting>
  )
}

export function AboutSettings() {
  const owner = useIsOwner()
  return (
    <>
      <div className="card about">
        <div>
          <h4>
            <Brand />
          </h4>
          <p>Version {import.meta.env.VERSION}</p>
        </div>
        <a className="button" href={WEBSITE} target="_blank" rel="noopener noreferrer">
          <GlobeIcon />
          magicbymati.dev
        </a>
      </div>
      <History />
      {!isDemo && owner && (
        <>
          <UpdateCard />
          <AutomaticCheck />
          <AppUpdates />
        </>
      )}
    </>
  )
}
