import type { HostStatus, Telemetry } from '../data/types'
import { findComputer } from '../state/computers'
import type { ComputerId } from '../state/computers'

/** Draws the content of a small display. The colour is already set. */
export type DrawDisplay = (context: CanvasRenderingContext2D, width: number, height: number, history: Telemetry[]) => void

const font = (size: number, weight = 600) => `${weight} ${size}px 'Inter Tight Variable', sans-serif`
const BARS = 16

/** Processor load of a server with its last minutes, temperature and power. */
export const drawServer = (id: ComputerId): DrawDisplay => (context, width, height, history) => {
  const read = (sample?: Telemetry): HostStatus | undefined => {
    const host = sample && findComputer(sample, id)
    return host && !host.problem ? host : undefined
  }
  const host = read(history.at(-1))
  if (!host) return
  const edge = width * 0.05
  context.font = font(height * 0.2)
  context.fillText('CPU', edge, height * 0.27)
  context.textAlign = 'right'
  context.font = font(height * 0.44, 680)
  context.fillText(`${Math.round(host.cpu * 100)}%`, width - edge, height * 0.47)
  const hottest = Math.max(...host.cpuTemperatures)
  const values = [Number.isFinite(hottest) && `${Math.round(hottest)}°C`, host.power !== null && `${Math.round(host.power)}W`]
  context.font = font(height * 0.19)
  context.fillText(values.filter(Boolean).join('  '), width - edge, height * 0.86)
  context.textAlign = 'left'
  const step = (width * 0.46) / BARS
  for (let index = 0; index < BARS; index++) {
    const load = read(history.at((index - BARS) * 3 + 2))?.cpu ?? 0
    const bar = height * (0.04 + load * 0.42)
    context.fillRect(edge + index * step, height * 0.88 - bar, step * 0.68, bar)
  }
}

/** Download of the firewall. */
export const drawFirewall: DrawDisplay = (context, width, height, history) => {
  const firewall = history.at(-1)?.firewall
  if (!firewall || firewall.problem) return
  const speed = firewall.download ?? 0
  const edge = width * 0.06
  context.font = font(height * 0.22)
  context.fillText('WAN', edge, height * 0.32)
  context.font = font(height * 0.4, 680)
  context.fillText(`${speed < 10 ? speed.toFixed(1) : Math.round(speed)} Mbit/s`, edge, height * 0.8)
}

const CELLS = 5

/** Battery of a UPS with its charge, the load and the voltage of the mains. */
export const drawUps: DrawDisplay = (context, width, height, history) => {
  const ups = history.at(-1)?.ups
  if (!ups || ups.problem || !ups.status) return
  const edge = width * 0.06
  const [left, top, wide, high] = [edge, height * 0.15, width * 0.4, height * 0.4]
  const line = height * 0.035
  context.lineWidth = line
  context.strokeStyle = context.fillStyle
  context.strokeRect(left + line / 2, top, wide, high)
  context.fillRect(left + wide + line, top + high * 0.28, line * 1.6, high * 0.44)
  const step = (wide - line * 2.4) / CELLS
  const cells = Math.ceil((ups.charge ?? 0) * CELLS - 0.1)
  for (let index = 0; index < cells; index++) {
    context.fillRect(left + line * 1.9 + index * step, top + line * 1.4, step * 0.78, high - line * 2.8)
  }
  context.textAlign = 'right'
  context.font = font(height * 0.4, 680)
  if (ups.charge !== null) context.fillText(`${Math.round(ups.charge * 100)}%`, width - edge, height * 0.5)
  context.font = font(height * 0.19)
  const load = ups.power !== null ? `${Math.round(ups.power)} W` : ups.load !== null ? `Load ${Math.round(ups.load * 100)}%` : ''
  context.fillText(load, width - edge, height * 0.86)
  context.textAlign = 'left'
  context.fillText(ups.onBattery ? 'On battery' : ups.voltage !== null ? `Mains ${Math.round(ups.voltage)} V` : 'Mains', edge, height * 0.86)
}
