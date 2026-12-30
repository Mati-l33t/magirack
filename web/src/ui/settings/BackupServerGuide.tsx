import { useState } from 'react'
import { source } from '../../data/source'
import type { BackupServerForm } from '../../data/types'
import { Command } from './Command'
import { CertificateQuestion, CodeForm, Step } from './Connection'
import { useConnect } from './useConnect'

const FINGERPRINT = "proxmox-backup-manager cert info | sed -n 's/^Fingerprint (sha256): //p'"

/** Prints the address, the certificate and a new read-only token as one code. */
const COMMANDS = `proxmox-backup-manager user create magirack@pbs --comment "MagiRack, read only" 2>/dev/null
proxmox-backup-manager user delete-token magirack@pbs rack 2>/dev/null
TOKEN=$(proxmox-backup-manager user generate-token magirack@pbs rack)
proxmox-backup-manager acl update / Audit --auth-id magirack@pbs
proxmox-backup-manager acl update / Audit --auth-id 'magirack@pbs!rack'
CERT=$(${FINGERPRINT})
echo; echo "$(hostname -I | awk '{print $1}'):8007|$CERT|$TOKEN" | base64 -w0; echo; echo`

interface GuideProps {
  /** Number of the connected server that is connected anew. Without it one is added. */
  server?: number
  onConnected: () => void
}

const useConnectBackupServer = ({ server, onConnected }: GuideProps) =>
  useConnect((form: BackupServerForm) => source.connectBackupServer(form, server), onConnected)

function ByHand(props: GuideProps) {
  const { busy, error, fingerprint, connect } = useConnectBackupServer(props)
  const [form, setForm] = useState({ address: '', tokenId: 'magirack@pbs!rack', secret: '' })
  const field = (key: keyof typeof form) => ({
    name: key,
    value: form[key],
    onChange: (event: { target: HTMLInputElement }) => setForm({ ...form, [key]: event.target.value }),
  })
  return (
    <ol className="steps">
      <Step title="Create a user and a token">
        <p>
          In Proxmox Backup Server, open Configuration, Access Control. Add the user <code>magirack</code> with the realm Proxmox Backup
          authentication server. Then add the API token <code>rack</code> for it, and copy the secret right away, because it is shown only once.
        </p>
      </Step>
      <Step title="Allow both of them to look">
        <p>
          Under Permissions, add the role <strong>Audit</strong> on the path <code>/</code> twice: once for the user and once for the API token.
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
            <span>Address of Proxmox Backup Server</span>
            <input type="text" required autoComplete="off" spellCheck={false} placeholder="192.0.2.30" {...field('address')} />
          </label>
          <label className="field">
            <span>Token ID</span>
            <input type="text" required autoComplete="off" spellCheck={false} {...field('tokenId')} />
          </label>
          <label className="field">
            <span>Secret</span>
            <input type="password" required autoComplete="off" {...field('secret')} />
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
              Proxmox Backup Server signs its own certificate, so please compare it once. The command below prints the right fingerprint in its
              shell. It should be:
            </CertificateQuestion>
            <Command>{FINGERPRINT}</Command>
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

/** Explains how to connect Proxmox Backup Server over its API. */
export function BackupServerGuide(props: GuideProps) {
  const { busy, error, connect } = useConnectBackupServer(props)
  return (
    <>
      <ol className="steps">
        <Step title="Open the shell of the backup server">
          <p>In Proxmox Backup Server, open Administration, Shell. You can also connect with SSH as root.</p>
        </Step>
        <Step title="Paste these commands and press Enter">
          <Command>{COMMANDS}</Command>
          <p>
            They create the user <code>magirack@pbs</code> with the role Audit, which can look at everything and change nothing, and a token for
            it. Running them again replaces the old token.
          </p>
        </Step>
        <Step title="Paste the code here">
          <p>The commands end with a long code. It contains the token, so do not share it.</p>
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
