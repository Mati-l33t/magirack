import { BackupServerGuide } from './BackupServerGuide'
import { NasServers } from './NasServers'
import type { GuideProps } from './NasServers'

const Guide = ({ server, onConnected }: GuideProps) => <BackupServerGuide server={server?.id} onConnected={onConnected} />

const LEAD = 'It takes about two minutes. MagiRack only reads your backup server and never needs your password.'

export const BackupServerSettings = () => <NasServers section="backup-server" lead={LEAD} guide={Guide} />
