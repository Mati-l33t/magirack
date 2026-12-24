import { ago, bytes, duration, percent, weekday } from '../../format'
import { HeatMeter, Meter } from '../../Meter'
import { ServiceList } from '../../ServiceList'
import { SpecCard } from '../../SpecCard'
import { useFirewall } from './useFirewall'

export function FirewallSystem() {
  const { details, name, version, uptime, diskUsed, diskTotal, memoryTotal, services } = useFirewall()
  const update = !details ? null : details.newVersion ? `${details.newVersion} is available` : details.checked > 0 ? `Up to date, checked ${ago(details.checked)}` : null
  return (
    <>
      {details && details.notices.length > 0 && (
        <section>
          <div className="section-title">
            <h3>Messages from pfSense</h3>
            <p>Confirm them in pfSense, with the bell at the top</p>
          </div>
          <ul className="notices">
            {details.notices.toReversed().map(({ time, text }) => (
              <li key={`${time} ${text}`} className="card">
                <time>{weekday(time)}</time>
                {text}
              </li>
            ))}
          </ul>
        </section>
      )}
      <div className="halves">
        <SpecCard
          title="Firewall"
          items={[
            ['Name', name],
            ['pfSense', version],
            ['Update', update],
            ['Memory', memoryTotal === null ? null : bytes(memoryTotal)],
            ['Uptime', duration(uptime)],
            ['Last start', details?.unclean ? 'After it went off without a shutdown' : null],
          ]}
        >
          {typeof details?.temperature === 'number' && <HeatMeter label="Temperature" temperature={details.temperature} />}
        </SpecCard>
        {diskUsed !== null && diskTotal !== null && (
          <SpecCard title="Disk" items={[['Free', bytes(diskTotal - diskUsed)]]}>
            <Meter label={`${bytes(diskUsed)} of ${bytes(diskTotal)}`} value={percent(diskUsed / diskTotal)} ratio={diskUsed / diskTotal} limits={[0.85, 0.95]} />
          </SpecCard>
        )}
      </div>
      {services.length > 0 && (
        <section>
          <div className="section-title">
            <h3>Services</h3>
            {!details && <p>Those that are running now</p>}
          </div>
          <ServiceList services={services} />
        </section>
      )}
    </>
  )
}
