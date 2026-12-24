/**
 * Pictures for the screen of the rack console. The measures are pixels of the picture. Each comes in two versions:
 * a glance with few large values for a screen that is small in the view, and everything for one that is close.
 */

import type { Theme } from '../state/app'

export const PICTURE = { width: 1600, height: 1000 }

const EDGE = 70
const RIGHT = PICTURE.width - EDGE

/** The same colours as the pages of the app. */
const PALETTES = {
  dark: {
    background: '#08080a',
    text: '#e9e9ec',
    muted: '#8f8f97',
    track: '#26262b',
    accent: '#ff5f00',
    line: '#ff5f00',
    fill: ['#ff5f0055', '#ff5f0000'],
    ok: '#35e08e',
    warning: '#ffb020',
    failed: '#ff5a4f',
  },
  light: {
    background: '#f6f3ee',
    text: '#161513',
    muted: '#5d5a54',
    track: '#dad5cb',
    accent: '#ff5f00',
    line: '#e05300',
    fill: ['#ff5f0047', '#ff5f0005'],
    ok: '#137a45',
    warning: '#8f5a00',
    failed: '#bd2018',
  },
} satisfies Record<Theme, Record<string, string | string[]>>

/** How a picture is drawn. */
export interface Style {
  theme: Theme
  glance: boolean
}

type Palette = (typeof PALETTES)[Theme]
type Context = CanvasRenderingContext2D
export type Tone = 'text' | 'muted' | 'ok' | 'warning' | 'failed'

export interface Fact {
  label: string
  value: string
  /** From 0 to 1, or null when there is no limit to compare with. */
  share: number | null
}

export interface Line {
  /** Empty for things that are still going on. */
  time: string
  text: string
  /** How it ended, in one word. */
  outcome?: string
  tone: Tone
}

export const sans = (size: number, weight: number) => `${weight} ${size}px 'Inter Tight Variable', sans-serif`
const mono = (size: number) => `400 ${size}px 'Geist Mono Variable', monospace`

/** Ends when the fonts can be used in a picture. */
export const loadFonts = (text?: string) => Promise.all([sans(40, 500), mono(40)].map((font) => document.fonts.load(font, text)))

function write(c: Context, text: string, x: number, y: number, font: string, color: string, align: CanvasTextAlign = 'left') {
  c.font = font
  c.fillStyle = color
  c.textAlign = align
  c.fillText(text, x, y)
}

function bar(c: Context, x: number, y: number, width: number, height: number, radius: number, color: string) {
  c.beginPath()
  c.roundRect(x, y, width, height, radius)
  c.fillStyle = color
  c.fill()
}

function logo(c: Context, colors: Palette, x: number, y: number, unit: number) {
  const row = (index: number, shift: number, color: string) =>
    bar(c, x + shift * unit, y + index * 6.75 * unit, 18 * unit, 4.5 * unit, 1.2 * unit, color)
  row(0, 0, colors.accent)
  row(1, 3.5, colors.text)
  row(2, 0, colors.accent)
}

/** Shortens a text that is too long for its place. */
function fit(c: Context, text: string, font: string, width: number) {
  c.font = font
  if (c.measureText(text).width <= width) return text
  let end = text.length
  while (end > 0 && c.measureText(`${text.slice(0, end)}…`).width > width) end--
  return `${text.slice(0, end).trimEnd()}…`
}

/** Font in which a text fills its place, at most as large as asked for. */
function fittingFont(c: Context, text: string, size: number, weight: number, width: number) {
  c.font = sans(size, weight)
  return sans(Math.floor(size * Math.min(1, width / c.measureText(text).width)), weight)
}

/** Empties the picture and returns its colours. */
function begin(c: Context, { theme }: Style): Palette {
  const colors = PALETTES[theme]
  c.fillStyle = colors.background
  c.fillRect(0, 0, PICTURE.width, PICTURE.height)
  return colors
}

function title(c: Context, colors: Palette, note: string) {
  logo(c, colors, 352, 384, 8)
  write(c, 'MagiRack', 552, 516, sans(172, 680), colors.text)
  write(c, note, PICTURE.width / 2, 680, sans(76, 500), colors.muted, 'center')
}

/** Shown until there is something to report. */
export function drawTitle(c: Context, note: string, style: Style) {
  title(c, begin(c, style), note)
}

export interface StandbyPicture {
  devices: { name: string; state: string; tone: Tone }[]
  /** Characters typed into the form. Null while the form itself is on the screen, and after signing in. */
  typed: number | null
  /** The form is gone, so there is room for large letters. */
  starting: boolean
}

const DOT_PITCH = 60
const MOST_DOTS = 24

/** The rack before and while it starts. */
export function drawStandby(c: Context, { devices, typed, starting }: StandbyPicture, style: Style) {
  const colors = begin(c, style)
  const glow = c.createRadialGradient(PICTURE.width / 2, 1100, 50, PICTURE.width / 2, 1100, 900)
  glow.addColorStop(0, '#ff5f002e')
  glow.addColorStop(1, '#ff5f0000')
  c.fillStyle = glow
  c.fillRect(0, 0, PICTURE.width, PICTURE.height)

  if (typed !== null) {
    title(c, colors, typed > 0 ? '' : 'Waiting for your password')
    const dots = Math.min(typed, MOST_DOTS)
    for (let index = 0; index < dots; index++) {
      const x = PICTURE.width / 2 + (index - (dots - 1) / 2) * DOT_PITCH
      bar(c, x - 17, 640, 34, 34, 17, colors.accent)
    }
    return
  }
  const row = starting && style.glance ? { first: 260, pitch: 180, state: 860, font: mono(92) } : { first: 92, pitch: 44, state: EDGE + 252, font: mono(28) }
  devices.forEach(({ name, state, tone }, index) => {
    const y = row.first + index * row.pitch
    write(c, name, EDGE, y, row.font, colors.muted)
    write(c, state, row.state, y, row.font, colors[tone])
  })
}

/** One value over time, with times and values from 0 to 1. */
export interface Course {
  label: string
  points: { at: number; value: number }[]
}

export interface Row {
  name: string
  /** Only in the version for a close view. */
  detail: string
  value: string
  /** Length of the bar from 0 to 1, or null for none. */
  share: number | null
  tone: Tone
}

export type Picture =
  | { kind: 'values'; facts: Fact[]; course: Course; lines: Line[] }
  | { kind: 'rows'; title: string; rows: Row[] }
  /** `marks` has one for each thing that was counted. */
  | { kind: 'tally'; title: string; value: string; note: string; tone: Tone; marks: Tone[]; rows: Row[] }
  | { kind: 'log'; title: string; lines: Line[] }

export interface StatusPicture {
  name: string
  uptime: string
  clock: string
  /** Which of the pictures that take turns this is. */
  turn: number
  turns: number
  picture: Picture
}

type Kind<K extends Picture['kind']> = Extract<Picture, { kind: K }>

/** The chart always reaches at least this value, so an idle server looks idle. */
const LOWEST_PEAK = 0.2
const CHART = { left: EDGE, right: RIGHT, top: 470, bottom: 620, line: 5 }
type Chart = typeof CHART

function drawCourse(c: Context, colors: Palette, { points }: Course, { left, right, top, bottom, line }: Chart) {
  if (points.length < 2) return
  const peak = Math.max(LOWEST_PEAK, ...points.map(({ value }) => value))
  c.beginPath()
  for (const { at, value } of points) c.lineTo(left + at * (right - left), bottom - (value / peak) * (bottom - top))
  c.strokeStyle = colors.line
  c.lineWidth = line
  c.lineJoin = 'round'
  c.stroke()
  c.lineTo(right, bottom)
  c.lineTo(left + points[0].at * (right - left), bottom)
  c.closePath()
  const fill = c.createLinearGradient(0, top, 0, bottom)
  colors.fill.forEach((color, index) => fill.addColorStop(index, color))
  c.fillStyle = fill
  c.fill()
}

function meter(c: Context, colors: Palette, { share, tone }: Pick<Row, 'share' | 'tone'>, x: number, y: number, width: number, height: number) {
  if (share === null) return
  bar(c, x, y, width, height, height / 2, colors.track)
  if (share > 0) bar(c, x, y, Math.max(height, width * Math.min(1, share)), height, height / 2, tone === 'text' ? colors.accent : colors[tone])
}

/** Small lights that tell which picture this is. */
function drawTurns(c: Context, colors: Palette, { turn, turns }: StatusPicture, y: number, unit: number) {
  if (turns < 2) return
  const [short, long, gap] = [unit, unit * 3.4, unit * 0.9]
  let x = (PICTURE.width - ((turns - 1) * (short + gap) + long)) / 2
  for (let index = 0; index < turns; index++) {
    const width = index === turn ? long : short
    c.globalAlpha = index === turn ? 1 : 0.5
    bar(c, x, y, width, unit, unit / 2, index === turn ? colors.accent : colors.muted)
    x += width + gap
  }
  c.globalAlpha = 1
}

/** One square for each thing, in as many rows as they need. */
function drawMarks(c: Context, colors: Palette, marks: Tone[], top: number, height: number, gap: number) {
  const rows = Math.ceil(marks.length / 20)
  const columns = Math.ceil(marks.length / rows)
  const [width, tall] = [(RIGHT - EDGE + gap) / columns - gap, (height + gap) / rows - gap]
  marks.forEach((tone, index) => {
    const [x, y] = [EDGE + (index % columns) * (width + gap), top + Math.floor(index / columns) * (tall + gap)]
    bar(c, x, y, width, tall, Math.min(14, tall / 4), colors[tone])
  })
}

const GLANCE_ROWS = 3
const GLANCE_LINES = 5
const GLANCE_TITLE = 92

/** The same with few large letters, which can be read from the other side of the room. */
const GLANCES: { [K in Picture['kind']]: (c: Context, colors: Palette, picture: Kind<K>) => void } = {
  values: (c, colors, { facts, course, lines }) => {
    const [main, ...others] = facts
    write(c, main.label, EDGE, 150, sans(GLANCE_TITLE, 540), colors.muted)
    write(c, main.value, EDGE - 12, 436, sans(330, 680), colors.text)
    const free = RIGHT - EDGE - c.measureText(main.value).width - 60
    others.slice(0, 2).forEach(({ label, value }, index) => {
      const y = 128 + index * 226
      write(c, label, RIGHT, y, sans(78, 540), colors.muted, 'right')
      write(c, value, RIGHT, y + 128, fittingFont(c, value, 144, 660, free), colors.text, 'right')
    })

    const [first, ...more] = lines
    drawCourse(c, colors, course, { left: 0, right: PICTURE.width, top: 530, bottom: first ? 760 : 880, line: 15 })
    if (!first) return
    const rest = more.length > 0 ? `+${more.length}` : ''
    bar(c, EDGE, 814, 44, 44, 22, colors[first.tone])
    write(c, fit(c, first.text, sans(84, 600), RIGHT - EDGE - 72 - (rest ? 140 : 0)), EDGE + 72, 865, sans(84, 600), colors[first.tone])
    write(c, rest, RIGHT, 865, sans(84, 600), colors.muted, 'right')
  },
  rows: (c, colors, { title: heading, rows }) => {
    write(c, heading, EDGE, 150, sans(GLANCE_TITLE, 540), colors.muted)
    rows.slice(0, GLANCE_ROWS).forEach((row, index) => {
      const y = 340 + index * 236
      const value = sans(124, 680)
      write(c, row.value, RIGHT, y, value, colors[row.tone], 'right')
      const free = RIGHT - EDGE - c.measureText(row.value).width - 60
      write(c, fit(c, row.name, sans(112, 600), free), EDGE, y, sans(112, 600), colors.text)
      meter(c, colors, row, EDGE, y + 40, RIGHT - EDGE, 26)
    })
  },
  tally: (c, colors, { title: heading, value, note, tone, marks }) => {
    write(c, heading, EDGE, 150, sans(GLANCE_TITLE, 540), colors.muted)
    write(c, value, EDGE - 10, 420, fittingFont(c, value, 280, 680, RIGHT - EDGE), colors.text)
    write(c, fit(c, note, sans(96, 600), RIGHT - EDGE), EDGE, 580, sans(96, 600), colors[tone])
    drawMarks(c, colors, marks, 670, 200, 18)
  },
  log: (c, colors, { title: heading, lines }) => {
    write(c, heading, EDGE, 150, sans(GLANCE_TITLE, 540), colors.muted)
    lines.slice(0, GLANCE_LINES).forEach(({ text, tone }, index) => {
      const y = 312 + index * 134
      bar(c, EDGE, y - 52, 44, 44, 22, colors[tone])
      write(c, fit(c, text, mono(88), RIGHT - EDGE - 84), EDGE + 84, y, mono(88), colors.text)
    })
  },
}

const LINES = 5
const FACTS = 4
/** Where the lists of the full version start. */
const LIST = 316

/** Rows with everything that is known, for the full version. */
function drawRows(c: Context, colors: Palette, rows: Row[], top: number) {
  rows.forEach((row, index) => {
    const y = top + index * 80
    const bars = row.share !== null
    write(c, fit(c, row.name, sans(44, 580), 430), EDGE, y, sans(44, 580), colors.text)
    write(c, fit(c, row.detail, sans(34, 480), bars ? 470 : 640), EDGE + 460, y, sans(34, 480), colors.muted)
    meter(c, colors, row, EDGE + 960, y - 22, 300, 12)
    write(c, row.value, RIGHT, y, sans(46, 640), colors[row.tone], 'right')
  })
}

const FULL: { [K in Picture['kind']]: (c: Context, colors: Palette, picture: Kind<K>) => void } = {
  values: (c, colors, { facts, course, lines }) => {
    facts.slice(0, FACTS).forEach(({ label, value, share }, index) => {
      const x = EDGE + index * 372
      write(c, label, x, 222, sans(38, 500), colors.muted)
      write(c, value, x, 316, fittingFont(c, value, 88, 620, 340), colors.text)
      meter(c, colors, { share, tone: 'text' }, x, 346, 330, 10)
    })
    if (course.points.length > 1) write(c, `${course.label}, last 5 minutes`, EDGE, 432, sans(32, 500), colors.muted)
    drawCourse(c, colors, course, CHART)
    lines.slice(0, LINES).forEach(({ text, tone }, index) => {
      write(c, fit(c, text, mono(38), RIGHT - EDGE), EDGE, 712 + index * 54, mono(38), colors[tone])
    })
  },
  rows: (c, colors, { title: heading, rows }) => {
    write(c, heading, EDGE, 226, sans(40, 540), colors.muted)
    drawRows(c, colors, rows, LIST)
  },
  tally: (c, colors, { title: heading, value, note, tone, marks, rows }) => {
    write(c, heading, EDGE, 226, sans(40, 540), colors.muted)
    write(c, value, EDGE - 4, 356, sans(130, 660), colors.text)
    const start = EDGE + c.measureText(value).width + 44
    write(c, fit(c, note, sans(46, 580), RIGHT - start), start, 356, sans(46, 580), colors[tone])
    drawMarks(c, colors, marks, 410, 70, 12)
    drawRows(c, colors, rows.slice(0, 5), 576)
  },
  log: (c, colors, { title: heading, lines }) => {
    write(c, heading, EDGE, 226, sans(40, 540), colors.muted)
    lines.forEach(({ time, text, outcome = '', tone }, index) => {
      const y = LIST + index * 55
      write(c, time, EDGE, y, mono(38), colors.muted)
      write(c, outcome, RIGHT, y, mono(38), colors[tone], 'right')
      write(c, fit(c, text, mono(38), 960), EDGE + 200, y, mono(38), colors.text)
    })
  },
}

/** What the running rack is doing. */
export function drawStatus(c: Context, status: StatusPicture, style: Style) {
  const colors = begin(c, style)
  const { name, uptime, clock, picture } = status
  const draw = (style.glance ? GLANCES : FULL)[picture.kind] as (c: Context, colors: Palette, picture: Picture) => void
  draw(c, colors, picture)
  drawTurns(c, colors, status, style.glance ? 934 : 966, style.glance ? 22 : 12)
  if (style.glance) return

  logo(c, colors, EDGE, 66, 3)
  const nameFont = sans(52, 650)
  const shownName = fit(c, name, nameFont, 620)
  write(c, shownName, 156, 112, nameFont, colors.text)
  const nameEnd = 156 + c.measureText(shownName).width
  write(c, uptime, nameEnd + 26, 112, sans(38, 500), colors.muted)
  write(c, clock, RIGHT, 118, sans(74, 600), colors.text, 'right')
}
