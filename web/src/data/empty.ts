import type { HostStatus, Telemetry } from './types'

/** Shown before the first data arrives. */
export const EMPTY: Telemetry = {
  time: 0,
  hosts: [],
  nas: null,
  dockers: [],
  firewall: null,
  switch: null,
  ups: null,
  control: { nas: false },
  limits: { processor: 85 },
  signs: { nas: '', firewall: '', switch: '', ups: '' },
  attention: [],
}

/** Stands for a server that is not known yet. */
export const EMPTY_HOST: HostStatus = {
  id: '',
  name: '',
  sign: '',
  cluster: '',
  control: { guests: false, consoles: false },
  problem: null,
  model: '',
  processor: '',
  version: '',
  uptime: 0,
  cpu: 0,
  cpuTemperatures: [],
  fanSpeeds: [],
  memoryUsed: 0,
  memoryTotal: 0,
  power: null,
  updates: null,
  disks: [],
  pools: [],
  storages: [],
  guests: [],
}
