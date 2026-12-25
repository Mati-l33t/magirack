import { Command } from './Command'

/** For a server with a program from before this version of MagiRack. */
export function NasUpdate({ commands, device = 'NAS' }: { commands: string; device?: string }) {
  return (
    <section className="permission">
      <h3>There is a newer program for your {device}</h3>
      <p>
        It has the latest fixes and sends everything that MagiRack can show, such as the versions of your Docker apps{device === 'NAS' && ' and the system log'}.
        Paste these commands once into a shell on the {device}, as root. They replace the small program that MagiRack reads from.
      </p>
      <Command>{commands}</Command>
      <p>The new values show up by themselves after a few seconds. You do not need the code at the end.</p>
    </section>
  )
}
