import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'
import { createServer } from 'vite'

// The modules are loaded the same way as in the browser, only without one.
// The timeline gets a recording without gaps, and nothing around it that needs a page.
const timelineParts = {
  name: 'timeline-parts',
  enforce: 'pre',
  resolveId: (id, importer) => (importer?.endsWith('/state/replay.ts') && id.startsWith('.') ? `\0${id}` : null),
  load: (id) =>
    ({
      '\0../data/source': 'export const source = { moments: async (from, step, count) => Array.from({ length: count }, (_, index) => ({ time: from + index * step })) }',
      '\0./telemetry': 'export const goLive = () => {}\nexport const showPast = () => {}',
      '\0./route': 'export const readRoute = () => ({})',
    })[id],
}

let vite
let load
before(async () => {
  vite = await createServer({ plugins: [timelineParts], configFile: false, logLevel: 'error', appType: 'custom', server: { middlewareMode: true, ws: false, watch: null }, optimizeDeps: { noDiscovery: true } })
  load = (path) => vite.ssrLoadModule(path)
})
after(() => vite.close())

const link = (path, icon) => ({ name: path, url: `https://demo.example/${path}`, icon })
const rackWith = (...apps) => ({ hosts: [{ guests: [{ apps }] }], nasServers: [], dockers: [] })

test('availability does not lose a digit, and only a perfect one is 100%', async () => {
  const { availability } = await load('/src/ui/format.ts')
  for (let good = 0; good < 1000; good++) {
    const digits = good === 999 ? 2 : 1
    assert.equal(availability(good / 1000), `${(good / 10).toFixed(digits)}%`)
  }
  assert.equal(availability(1), '100%')
  // One failed check in a whole month.
  assert.equal(availability(1 - 1 / 1_296_000), '99.99%')
})

test('uptime counts the recorded time, not the periods', async () => {
  const { barsOf, shareOf } = await load('/src/state/websites.ts')
  const points = [
    { time: 600, up: 1, recorded: 300 },
    { time: 900, up: 0, recorded: 60 },
  ]
  assert.equal(shareOf(points), 5 / 6)
  assert.equal(shareOf([]), null)
  assert.equal(shareOf([{ time: 600, recorded: 60 }]), null)
  assert.deepEqual(barsOf([{ time: 0, up: 0, recorded: 60 }, ...points], 300, 1500, 2), [
    { start: 300, up: 1 },
    { start: 900, up: 0 },
  ])
  assert.deepEqual(barsOf(points, 600, 1800, 2), [
    { start: 600, up: 5 / 6 },
    { start: 1200, up: null },
  ])
})

test('the icon does not depend on the order of the links', async () => {
  const { appsOf, iconOf, linksOf } = await load('/src/state/websites.ts')
  const chosen = (links, website = { siteIcon: 'site' }) => iconOf(website, 'https://demo.example/b', linksOf(rackWith(...links)))
  const [plain, other, same] = [link('a', ''), link('a', 'other'), link('b', 'same')]
  assert.equal(chosen([plain, same]), 'same')
  assert.equal(chosen([same, plain]), 'same')
  assert.equal(chosen([other, same]), 'same')
  assert.equal(chosen([same, other]), 'same')
  assert.equal(chosen([other]), 'other')
  assert.equal(chosen([plain]), 'site')
  assert.equal(chosen([same], { icon: 'own', siteIcon: 'site' }), 'own')
  assert.equal(appsOf(rackWith(plain, same)).length, 1)
})

test('a late answer does not replace a newer one', async () => {
  const { inOrder } = await load('/src/state/useRequest.ts')
  const next = inOrder()
  const [first, second, third] = [next(), next(), next()]
  assert.equal(second(), true)
  assert.equal(first(), false)
  assert.equal(third(), true)
  // With a server slower than the refresh, every answer comes after the next question.
  const slow = inOrder()
  const waiting = [slow(), slow()]
  for (let round = 0; round < 5; round++) {
    assert.equal(waiting.shift()(), true)
    waiting.push(slow())
  }
})

test('a new timeline stops the old one from playing', async (t) => {
  globalThis.window = globalThis
  const { closeTimeline, openTimeline, play, seek, setSpan, useReplay } = await load('/src/state/replay.ts')
  const loaded = () => new Promise((done) => setImmediate(done))
  t.mock.timers.enable({ apis: ['setInterval'] })
  openTimeline()
  await loaded()
  seek(100)
  play()
  t.mock.timers.tick(1000)
  assert.ok(useReplay.getState().position > 100)
  setSpan('week')
  await loaded()
  const { playing, position } = useReplay.getState()
  assert.equal(playing, false)
  t.mock.timers.tick(5000)
  assert.equal(useReplay.getState().position, position)
  closeTimeline()
})

test('only a storage for backups is offered, the safest first', async () => {
  const { backupStorages } = await load('/src/state/backups.ts')
  const storage = (name, type, ...content) => ({ name, type, content })
  const hosts = [
    { id: '1.pve1', storages: [storage('all', 'nfs', 'images', 'backup'), storage('local', 'dir', 'iso'), storage('nas', 'nfs', 'backup')] },
    { id: '1.pve2', storages: [storage('nas', 'nfs', 'backup'), storage('vault', 'pbs', 'backup'), storage('x; reboot', 'dir', 'backup')] },
    { id: '11.other', storages: [storage('far', 'dir', 'backup')] },
  ]
  assert.deepEqual(backupStorages(hosts, 1), [
    { name: 'vault', backupServer: true, disks: false },
    { name: 'nas', backupServer: false, disks: false },
    { name: 'all', backupServer: false, disks: true },
  ])
})

test('a backup server has its own part of the settings, also while it is silent', async () => {
  const { serversOf } = await load('/src/state/servers.ts')
  const server = (id, system, problem = null) => ({ id, system, problem })
  const silent = { title: 'No answer', since: 0 }
  // Old recordings do not name the system.
  const telemetry = { nasServers: [server(0, 'OpenMediaVault'), server(1, 'Proxmox Backup Server', silent), server(2, undefined)], dockers: [server(3, 'Debian')] }
  const ids = (section) => serversOf(section, telemetry).map(({ id }) => id)
  assert.deepEqual([ids('nas'), ids('backup-server'), ids('docker')], [[0, 2], [1], [3]])
})

test('a backup of a container goes by the time of the last one', async () => {
  const { progressOf } = await load('/src/state/backupProgress.ts')
  const backup = { taskId: 'a', waiting: false, startedAt: 1000, progress: null, usual: 200 }
  assert.deepEqual(progressOf('lxc', backup, 1050), { ratio: 0.25, estimated: true, elapsed: 50, left: 150 })
  assert.equal(progressOf('lxc', backup, 1199).ratio, 0.95)
  // Longer than the last one, the first one ever, or still waiting: nobody can tell.
  for (const [entry, time] of [[backup, 1200], [{ ...backup, usual: null }, 1050], [{ ...backup, waiting: true }, 1050]]) assert.equal(progressOf('lxc', entry, time).ratio, null)
  assert.deepEqual(progressOf('vm', { ...backup, progress: 0.42 }, 1050), { ratio: 0.42, estimated: false, elapsed: 50, left: null })
  assert.equal(progressOf('lxc', backup, 990).elapsed, 0)
  assert.equal(progressOf('vm', backup, 1050).ratio, null)
})
