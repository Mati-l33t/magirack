import { source } from '../../data/source'
import { Command } from './Command'
import { CodeForm, Step } from './Connection'
import { NasServers } from './NasServers'
import type { GuideProps } from './NasServers'
import { useConnect } from './useConnect'

function Guide({ commands, server, onConnected }: GuideProps) {
  const { busy, error, connect } = useConnect((code: string) => source.connectNas('docker', code, server?.id), onConnected)
  return (
    <ol className="steps">
      <Step title="Open a shell as root">
        <p>
          Connect to the server with SSH as you usually do. If you do not use the account <code>root</code>, enter <code>sudo -i</code> or{' '}
          <code>su -</code> first. The server needs Debian or Ubuntu, and its SSH has to stay on.
        </p>
      </Step>
      <Step title="Paste these commands and press Enter">
        <Command>{commands}</Command>
        <p>
          They install a small program that reports your containers with their load and versions, and the state of the server. It takes no
          orders and changes nothing. MagiRack gets a key that can start this program and nothing else, so your password is never needed.
        </p>
        <p>
          The program needs the packages <code>python3</code>, <code>sudo</code> and <code>smartmontools</code>. If one of them is missing,
          the commands install it.
        </p>
      </Step>
      <Step title="Paste the code here">
        <p>The commands end with a long code. It is not secret.</p>
        <CodeForm busy={busy} error={error} onCode={connect} />
      </Step>
    </ol>
  )
}

const LEAD =
  'MagiRack reads the containers from Docker itself, so it does not matter whether you use Portainer, Compose or the command line. It only reads and never needs your password.'

export const DockerSettings = () => <NasServers section="docker" lead={LEAD} guide={Guide} />
