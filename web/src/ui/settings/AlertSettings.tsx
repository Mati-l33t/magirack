import { Fragment, useState } from 'react'
import type { FormEvent, ReactNode } from 'react'
import { source } from '../../data/source'
import type { AlertKind, AlertOptions, AlertRules, AlertSettings as Settings, AlertTarget } from '../../data/types'
import { useRequest } from '../../state/useRequest'
import { ago } from '../format'
import { PlusIcon } from '../icons'
import { Segments } from '../Segments'
import { Select } from '../Select'
import { Setting } from './Setting'
import { Stepper } from './Stepper'

const REFRESH_SECONDS = 15
const LONGEST_NAME = 40

interface Field {
  name: 'address' | 'secret' | 'port' | 'user' | 'from' | 'to'
  label: string
  type: 'url' | 'password' | 'text' | 'email'
  placeholder?: string
  optional?: boolean
}

interface Service {
  id: AlertKind
  name: string
  /** How to get what the form asks for. */
  help: ReactNode
  fields: Field[]
}

const SERVICES: Service[] = [
  {
    id: 'ntfy',
    name: 'ntfy',
    help: 'A free app for your phone that needs no account. Install ntfy, tap the plus and subscribe to the topic at the end of the address below. Anyone who knows the topic can read it, so keep the long random name.',
    fields: [
      { name: 'address', label: 'Address with the topic', type: 'url', placeholder: 'https://ntfy.sh/my-topic' },
      { name: 'secret', label: 'Access token, only for protected topics', type: 'password', optional: true },
    ],
  },
  {
    id: 'email',
    name: 'Email',
    help: 'MagiRack sends through your mail provider. Search its help for "SMTP" to find the server. Gmail, iCloud and many others want an app password, which you create in the settings of your account there. Outlook.com and Hotmail can get the messages, but they no longer let other programs send with a password.',
    fields: [
      { name: 'to', label: 'Send to', type: 'email', placeholder: 'you@example.com' },
      { name: 'address', label: 'Mail server', type: 'text', placeholder: 'smtp.example.com' },
      { name: 'port', label: 'Port', type: 'text', placeholder: '587' },
      { name: 'user', label: 'User name, mostly your address', type: 'text', optional: true },
      { name: 'secret', label: 'Password or app password', type: 'password', optional: true },
      { name: 'from', label: 'Sender, if it is another address', type: 'email', optional: true },
    ],
  },
  {
    id: 'telegram',
    name: 'Telegram',
    help: 'Write to @BotFather in Telegram, send /newbot and follow the questions. Then open your new bot, send it any message and paste its token here.',
    fields: [{ name: 'secret', label: 'Token of the bot', type: 'password' }],
  },
  {
    id: 'discord',
    name: 'Discord',
    help: 'In Discord, open the settings of a channel, then Integrations, Webhooks, New Webhook and Copy Webhook URL.',
    fields: [{ name: 'address', label: 'Webhook URL', type: 'url', placeholder: 'https://discord.com/api/webhooks/…' }],
  },
  {
    id: 'gotify',
    name: 'Gotify',
    help: 'In Gotify, create an application under Apps and copy its token.',
    fields: [
      { name: 'address', label: 'Address of your Gotify server', type: 'url', placeholder: 'https://gotify.example.com' },
      { name: 'secret', label: 'Token of the application', type: 'password' },
    ],
  },
  {
    id: 'webhook',
    name: 'Webhook',
    help: 'Sends JSON with the fields event_type, title, message, level, link and alerts to any program. With a secret, each message is signed with HMAC-SHA256 in the header X-Webhook-Signature-V2.',
    fields: [
      { name: 'address', label: 'Address', type: 'url', placeholder: 'http://192.168.1.10:8644/webhooks/alerts' },
      { name: 'secret', label: 'Secret, if the program checks signatures', type: 'password', optional: true },
    ],
  },
]
const serviceOf = (kind: AlertKind) => SERVICES.find(({ id }) => id === kind) ?? SERVICES[0]

const randomTopic = () => `https://ntfy.sh/magirack-${Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => (byte % 36).toString(36)).join('')}`

/** Runs changes one at a time and keeps the reason when one fails. */
function useWork(onDone: () => void) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const run = async (change: () => Promise<void>) => {
    setBusy(true)
    setError(null)
    try {
      await change()
      onDone()
    } catch (problem) {
      setError((problem as Error).message)
    }
    setBusy(false)
  }
  return { busy, error, run }
}

function Target({ target: { id, kind, name, place, serious, sentAt, problem }, onChange }: { target: AlertTarget; onChange: () => void }) {
  const [asking, setAsking] = useState(false)
  const { busy, error, run } = useWork(onChange)
  const service = serviceOf(kind).name
  const trouble = error ?? problem
  return (
    <div className="card alert-target">
      <div>
        <h4>{name || service}</h4>
        <p className="status" data-status={trouble ? 'failed' : 'ok'}>
          {trouble || (sentAt ? `Last message ${ago(sentAt)}` : 'Ready')}
        </p>
        <p>{[name && service, place].filter(Boolean).join(', ')}</p>
      </div>
      <label className="toggle">
        <span>Only serious alerts</span>
        <input type="checkbox" role="switch" checked={serious} disabled={busy} onChange={(event) => run(() => source.changeTarget(id, event.target.checked))} />
      </label>
      <div className="connection-actions">
        <button type="button" className="button" disabled={busy} onClick={() => run(() => source.testTarget(id))}>
          Send a test
        </button>
        {asking ? (
          <>
            <button type="button" className="button danger" disabled={busy} onClick={() => run(() => source.removeTarget(id))}>
              Yes, remove it
            </button>
            <button type="button" className="button" onClick={() => setAsking(false)}>
              Keep it
            </button>
          </>
        ) : (
          <button type="button" className="button" onClick={() => setAsking(true)}>
            Remove
          </button>
        )}
      </div>
    </div>
  )
}

function NewTarget({ onAdded, onCancel }: { onAdded: () => void; onCancel?: () => void }) {
  const [kind, setKind] = useState<AlertKind>('ntfy')
  const [topic] = useState(randomTopic)
  const { busy, error, run } = useWork(onAdded)
  const { name, help, fields } = serviceOf(kind)

  const add = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const values = new FormData(event.currentTarget)
    const text = (field: string) => String(values.get(field) ?? '').trim()
    const address = [text('address'), text('port')].filter(Boolean).join(':')
    void run(() => source.addTarget({ kind, name: text('name'), address, secret: text('secret'), user: text('user'), from: text('from'), to: text('to'), serious: false }))
  }

  return (
    <form className="card new-target" onSubmit={add}>
      <h4>Where should the messages go?</h4>
      <Segments label="Service" options={SERVICES} value={kind} onChange={setKind} />
      <Fragment key={kind}>
        <p>{help}</p>
        <div className="target-fields" data-service={kind}>
          {fields.map((field) => (
            <label key={field.name} className="field" data-field={field.name}>
              <span>{field.label}</span>
              <input
                type={field.type}
                name={field.name}
                className="mono"
                required={!field.optional}
                autoComplete={field.type === 'password' ? 'new-password' : 'off'}
                autoCapitalize="none"
                spellCheck={false}
                inputMode={field.name === 'port' ? 'numeric' : undefined}
                pattern={field.name === 'port' ? '[0-9]{1,5}' : undefined}
                defaultValue={field.name === 'port' ? field.placeholder : kind === 'ntfy' && field.name === 'address' ? topic : ''}
                placeholder={field.placeholder}
              />
            </label>
          ))}
          <label className="field" data-field="name">
            <span>Name, if you like</span>
            <input type="text" name="name" maxLength={LONGEST_NAME} autoComplete="off" placeholder={name} />
          </label>
        </div>
      </Fragment>
      {error && (
        <p className="problem" role="alert">
          {error}
        </p>
      )}
      <div className="connection-actions">
        <button type="submit" className="button primary" disabled={busy}>
          {busy ? 'Sending' : 'Send a test and save'}
        </button>
        {onCancel && (
          <button type="button" className="button" onClick={onCancel}>
            Cancel
          </button>
        )}
      </div>
    </form>
  )
}

function Targets({ targets, onChange }: { targets: AlertTarget[]; onChange: () => void }) {
  const [adding, setAdding] = useState(false)
  return (
    <>
      {targets.map((target) => (
        <Target key={target.id} target={target} onChange={onChange} />
      ))}
      {adding || targets.length === 0 ? (
        <NewTarget
          onAdded={() => {
            setAdding(false)
            onChange()
          }}
          onCancel={targets.length > 0 ? () => setAdding(false) : undefined}
        />
      ) : (
        <button type="button" className="button alert-add" onClick={() => setAdding(true)}>
          <PlusIcon />
          Add another place
        </button>
      )}
    </>
  )
}

const WAITS = [0, 1, 2, 5, 10, 15, 30, 60].map((minutes) => ({ id: String(minutes), name: minutes === 0 ? 'Not at all' : `${minutes} min` }))
const TIMES = Array.from({ length: 48 }, (_, index) => ({
  id: String(index * 30),
  name: `${String(Math.floor(index / 2)).padStart(2, '0')}:${index % 2 ? '30' : '00'}`,
}))

function Switch({ title, detail, checked, onChange }: { title: string; detail: string; checked: boolean; onChange: (checked: boolean) => void }) {
  return (
    <Setting title={title} detail={detail}>
      <label className="toggle">
        <span className="visually-hidden">{title}</span>
        <input type="checkbox" role="switch" checked={checked} onChange={(event) => onChange(event.target.checked)} />
      </label>
    </Setting>
  )
}

function When({ options, onChange }: { options: AlertOptions; onChange: (options: AlertOptions) => void }) {
  const { wait, solved, updates, quiet, link } = options
  const setQuiet = (change: Partial<AlertOptions['quiet']>) =>
    onChange({ ...options, quiet: { ...quiet, ...change, zone: Intl.DateTimeFormat().resolvedOptions().timeZone } })
  return (
    <>
      <h4 className="settings-part">When</h4>
      <Setting title="Wait first" detail="Short problems that solve themselves do not send a message.">
        <Select label="Wait" options={WAITS} value={String(wait)} onChange={(value) => onChange({ ...options, wait: Number(value) })} />
      </Setting>
      <Switch title="Tell me when it is solved" detail="Another message at the end, with how long it took." checked={solved} onChange={(checked) => onChange({ ...options, solved: checked })} />
      <Switch title="New versions of your apps" detail="One message when a Docker app on the NAS has an update." checked={updates} onChange={(checked) => onChange({ ...options, updates: checked })} />
      <Switch title="Quiet hours" detail="Messages wait until the end of this time." checked={quiet.on} onChange={(on) => setQuiet({ on })} />
      {quiet.on && (
        <>
          <div className="setting quiet-times">
            <Select label="From" options={TIMES} value={String(quiet.from)} onChange={(value) => setQuiet({ from: Number(value) })} />
            <Select label="to" options={TIMES} value={String(quiet.to)} onChange={(value) => setQuiet({ to: Number(value) })} />
          </div>
          <Switch title="Serious problems still come through" detail="For example a server that does not respond, or a failed backup." checked={quiet.urgent} onChange={(urgent) => setQuiet({ urgent })} />
        </>
      )}
      <Switch
        title="Link in the messages"
        detail={link ? `Opens the matching page at ${link}` : 'Opens the matching page, at the address that you use now.'}
        checked={link !== ''}
        onChange={(checked) => onChange({ ...options, link: checked ? location.origin : '' })}
      />
    </>
  )
}

function What({ rules, onChange }: { rules: AlertRules; onChange: (rules: AlertRules) => void }) {
  return (
    <>
      <h4 className="settings-part">What counts as a problem</h4>
      <p className="settings-hint">Devices that do not respond, failed backups and broken disks always do.</p>
      <Setting title="Hot processor" detail="From this temperature on.">
        <Stepper label="Hot processor" value={rules.processor} unit=" °C" min={40} max={110} step={5} onChange={(processor) => onChange({ ...rules, processor })} />
      </Setting>
      <Setting title="Full storage" detail="Storage of the servers and the NAS.">
        <Stepper label="Full storage" value={rules.storage} unit="%" min={50} max={95} step={5} onChange={(storage) => onChange({ ...rules, storage })} />
      </Setting>
      <Setting title="Full container" detail="The disk of a single container.">
        <Stepper label="Full container" value={rules.guestDisk} unit="%" min={50} max={95} step={5} onChange={(guestDisk) => onChange({ ...rules, guestDisk })} />
      </Setting>
      <Switch title="Stopped VMs and containers" detail="Those that should start together with the server." checked={rules.stoppedGuests} onChange={(stoppedGuests) => onChange({ ...rules, stoppedGuests })} />
      <Switch title="Missing backups" detail="VMs and containers without a recent backup." checked={rules.missingBackups} onChange={(missingBackups) => onChange({ ...rules, missingBackups })} />
    </>
  )
}

function Heartbeat({ heartbeat: { place, sentAt, problem }, onChange }: { heartbeat: Settings['heartbeat']; onChange: () => void }) {
  const { busy, error, run } = useWork(onChange)
  const trouble = error ?? problem
  return (
    <>
      <h4 className="settings-part">When MagiRack itself stops</h4>
      <div className="card new-target">
        <p>
          MagiRack cannot tell you about its own power cut. It can call an address every minute, and a service such as healthchecks.io or Uptime
          Kuma sends you a message when the calls stop.
        </p>
        {place ? (
          <>
            <p className="status" data-status={trouble ? 'failed' : 'ok'}>
              {trouble || `${place}, last call ${sentAt ? ago(sentAt) : 'not yet'}`}
            </p>
            <div className="connection-actions">
              <button type="button" className="button" disabled={busy} onClick={() => run(() => source.saveHeartbeat(''))}>
                Turn it off
              </button>
            </div>
          </>
        ) : (
          <form
            className="connect-form"
            onSubmit={(event) => {
              event.preventDefault()
              const address = String(new FormData(event.currentTarget).get('address')).trim()
              void run(() => source.saveHeartbeat(address))
            }}
          >
            <label className="field field-wide">
              <span className="visually-hidden">Address to call</span>
              <input type="url" name="address" className="mono" required autoComplete="off" spellCheck={false} placeholder="https://hc-ping.com/…" />
            </label>
            <button type="submit" className="button primary" disabled={busy}>
              {busy ? 'Calling' : 'Try and save'}
            </button>
          </form>
        )}
        {!place && error && (
          <p className="problem" role="alert">
            {error}
          </p>
        )}
      </div>
    </>
  )
}

/** Where messages go, when they are sent and what counts as a problem. */
export function AlertSettings() {
  const [version, setVersion] = useState(0)
  const { data, error } = useRequest(`alert settings ${version}`, source.alertSettings, REFRESH_SECONDS)
  // The page stays while it loads again after a change.
  const [latest, setLatest] = useState<Settings | null>(null)
  if (data && data !== latest) setLatest(data)
  // What the owner changed here counts until the page is left.
  const [changed, setChanged] = useState<Pick<Settings, 'options' | 'rules'> | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  if (!latest) return error && <p className="problem">{error}</p>

  const reload = () => setVersion(version + 1)
  const { options, rules } = changed ?? latest
  const save = async (next: Pick<Settings, 'options' | 'rules'>) => {
    setChanged(next)
    try {
      await source.saveAlertSettings(next.options, next.rules)
      setFailure(null)
    } catch (problem) {
      setFailure((problem as Error).message)
    }
  }
  return (
    <>
      <Targets targets={latest.targets} onChange={reload} />
      {failure && (
        <p className="problem" role="alert">
          {failure}
        </p>
      )}
      <When options={options} onChange={(next) => save({ options: next, rules })} />
      <What rules={rules} onChange={(next) => save({ options, rules: next })} />
      <Heartbeat heartbeat={latest.heartbeat} onChange={reload} />
    </>
  )
}
