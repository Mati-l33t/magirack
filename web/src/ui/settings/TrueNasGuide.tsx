import { useState } from 'react'
import { source } from '../../data/source'
import type { TrueNasForm } from '../../data/types'
import { Command } from './Command'
import { CertificateQuestion, CodeForm, Step } from './Connection'
import { useConnect } from './useConnect'

const FIELD = (name: string) => `python3 -c 'import json, sys; print(json.load(sys.stdin)["${name}"])'`

/** Prints the address, the certificate and a new read-only key as one code. */
const COMMANDS = `GROUP=$(midclt call group.query '[["group", "=", "truenas_readonly_administrators"]]' '{"get": true}' | ${FIELD('id')})
midclt call user.create '{"username": "magirack", "full_name": "MagiRack, read only", "group_create": true, "password_disabled": true, "smb": false, "groups": ['$GROUP']}' >/dev/null 2>&1
for ID in $(midclt call api_key.query '[["username", "=", "magirack"]]' | python3 -c 'import json, sys; [print(key["id"]) for key in json.load(sys.stdin)]'); do midclt call api_key.delete $ID >/dev/null; done
KEY=$(midclt call api_key.create '{"name": "magirack", "username": "magirack"}')
PORT=$(midclt call system.general.config | ${FIELD('ui_httpsport')})
CERT=$(openssl s_client -connect localhost:$PORT </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256)
echo; echo "$(hostname -I | awk '{print $1}'):$PORT|$CERT|$KEY" | base64 -w0; echo; echo`

const CERTIFICATE_COMMAND = 'openssl s_client -connect localhost:443 </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256'

interface GuideProps {
  /** Number of the connected server that is connected anew. Without it one is added. */
  server?: number
  onConnected: () => void
}

const useConnectTrueNas = ({ server, onConnected }: GuideProps) =>
  useConnect((form: TrueNasForm) => source.connectTrueNas(form, server), onConnected)

function ByHand(props: GuideProps) {
  const { busy, error, fingerprint, connect } = useConnectTrueNas(props)
  const [form, setForm] = useState({ address: '', user: 'magirack', key: '' })
  const field = (key: keyof typeof form) => ({
    name: key,
    value: form[key],
    onChange: (event: { target: HTMLInputElement }) => setForm({ ...form, [key]: event.target.value }),
  })
  return (
    <ol className="steps">
      <Step title="Create a user">
        <p>
          In TrueNAS, open Credentials, Users and add the user <code>magirack</code>. Select <strong>TrueNAS Access</strong> with the role{' '}
          <strong>Readonly Admin</strong>, switch off SMB access and turn on <strong>Disable Password</strong>.
        </p>
      </Step>
      <Step title="Create an API key">
        <p>
          Select the new user in the list and click <strong>Add API Key</strong>. Copy the key right away, because TrueNAS shows it only
          once.
        </p>
      </Step>
      <Step title="Enter the details here">
        <form
          className="connect-form connect-fields"
          onSubmit={(event) => {
            event.preventDefault()
            connect({ ...form, fingerprint: '' })
          }}
        >
          <label className="field field-wide">
            <span>Address of TrueNAS</span>
            <input type="text" required autoComplete="off" spellCheck={false} placeholder="192.0.2.20" {...field('address')} />
          </label>
          <label className="field">
            <span>User name</span>
            <input type="text" required autoComplete="off" spellCheck={false} {...field('user')} />
          </label>
          <label className="field">
            <span>API key</span>
            <input type="password" required autoComplete="off" {...field('key')} />
          </label>
          {!fingerprint && (
            <button type="submit" className="button primary" disabled={busy}>
              {busy ? 'Connecting' : 'Connect'}
            </button>
          )}
        </form>
        {fingerprint && (
          <>
            <CertificateQuestion fingerprint={fingerprint} busy={busy} onConfirm={() => connect({ ...form, fingerprint })}>
              TrueNAS signs its own certificate, so please compare it once. The command below prints the right fingerprint in the shell of
              TrueNAS. It should be:
            </CertificateQuestion>
            <Command>{CERTIFICATE_COMMAND}</Command>
          </>
        )}
        {error && (
          <p className="problem" role="alert">
            {error}
          </p>
        )}
      </Step>
    </ol>
  )
}

/** Explains how to connect TrueNAS over its own API. */
export function TrueNasGuide(props: GuideProps) {
  const { busy, error, connect } = useConnectTrueNas(props)
  return (
    <>
      <p className="settings-hint">
        TrueNAS is new in MagiRack and still a beta. It needs TrueNAS 25.10 or newer. MagiRack can only look at it, until you also allow it to
        start and stop your apps.
      </p>
      <ol className="steps">
        <Step title="Open the shell of TrueNAS">
          <p>In TrueNAS, open System, Shell.</p>
        </Step>
        <Step title="Paste these commands and press Enter">
          <Command>{COMMANDS}</Command>
          <p>
            They create the user <code>magirack</code> with the role Readonly Admin, which can look at everything and change nothing, and an API
            key for it. Running them again replaces the old key.
          </p>
        </Step>
        <Step title="Paste the code here">
          <p>The commands end with a long code. It contains the key, so do not share it.</p>
          <CodeForm busy={busy} error={error} onCode={(code) => connect({ code })} />
        </Step>
      </ol>
      <details className="more">
        <summary>Connect by hand instead</summary>
        <ByHand {...props} />
      </details>
    </>
  )
}
