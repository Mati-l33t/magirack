import { useNas, useNasSystem } from '../../../state/nas'
import { count, degrees, duration } from '../../format'
import { ServiceList } from '../../ServiceList'
import { SpecCard } from '../../SpecCard'

export function NasSystem() {
  const system = useNasSystem()
  const { model, processor, cores, temperature, uptime, version, kernel, updates, restart, services, backups } = useNas()
  return (
    <>
      <div className="halves">
        <SpecCard
          title="Server"
          items={[
            ['Model', model],
            ['Processor', processor],
            ['Threads', count(cores)],
            ['CPU temperature', temperature === null ? null : degrees(temperature)],
            ['Uptime', duration(uptime)],
          ]}
        />
        <SpecCard
          title="Software"
          items={[
            [system, version],
            ['Kernel', kernel],
            ['Updates', updates === null ? null : updates === 0 ? 'Up to date' : `${count(updates)} available`],
            ['Restart', backups ? null : restart ? 'Needed to finish an update' : 'Not needed'],
          ]}
        />
      </div>
      {services.length > 0 && (
        <section>
          <div className="section-title">
            <h3>Services</h3>
          </div>
          <ServiceList services={services} />
        </section>
      )}
    </>
  )
}
