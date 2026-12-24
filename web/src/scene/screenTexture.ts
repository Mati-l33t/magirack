import { CanvasTexture, MathUtils, MeshBasicMaterial, SRGBColorSpace } from 'three'
import { prefersReducedMotion } from '../state/motion'
import type { Paint } from './ConsolePicture'
import { PICTURE } from './screenPicture'

/** A line of light that uncovers the next picture. */
const WIPE = { seconds: 0.8, width: 14, color: '#ff5f00' }

/** Surface of the console screen, with a picture that can be drawn again in any size. */
export function createScreenTexture() {
  const canvas = document.createElement('canvas')
  const texture = new CanvasTexture(canvas)
  texture.colorSpace = SRGBColorSpace
  texture.anisotropy = 8
  const material = new MeshBasicMaterial({ map: texture, toneMapped: false })
  material.onBeforeCompile = (shader) => {
    // Prefers the sharper one of the prepared sizes, because text matters more here than smoothness.
    shader.fragmentShader = shader.fragmentShader.replace('#include <map_fragment>', 'diffuseColor *= texture2D(map, vMapUv, -0.6);')
  }
  const context = canvas.getContext('2d')
  /** The last picture, while the next one moves in. */
  const leaving = document.createElement('canvas')
  let latest: Parameters<Paint>[0] | null = null
  let shown = ''
  let scale = 0
  let progress = 1

  const show = () => {
    if (!context || !latest || scale === 0) return
    context.setTransform(scale, 0, 0, scale, 0, 0)
    latest(context)
    if (progress < 1) {
      const edge = MathUtils.smootherstep(progress, 0, 1)
      const [x, left] = [edge * PICTURE.width, edge * leaving.width]
      context.drawImage(leaving, left, 0, leaving.width - left, leaving.height, x, 0, PICTURE.width - x, PICTURE.height)
      context.fillStyle = WIPE.color
      context.fillRect(x - WIPE.width / 2, 0, WIPE.width, PICTURE.height)
    }
    texture.needsUpdate = true
  }
  const paint: Paint = (draw, id) => {
    if (latest && scale > 0 && id !== shown && !prefersReducedMotion()) {
      leaving.width = canvas.width
      leaving.height = canvas.height
      leaving.getContext('2d')?.drawImage(canvas, 0, 0)
      progress = 0
    }
    shown = id
    latest = draw
    show()
  }
  const move = (delta: number) => {
    if (progress === 1) return
    progress = Math.min(1, progress + delta / WIPE.seconds)
    show()
  }
  const resize = (next: number) => {
    if (next === scale) return
    scale = next
    canvas.width = Math.round(PICTURE.width * scale)
    canvas.height = Math.round(PICTURE.height * scale)
    // The graphics card keeps a texture in its first size.
    texture.dispose()
    show()
  }
  /** Shows the picture at once. The leaving one may have the colours of the other theme. */
  const settle = () => {
    progress = 1
    show()
  }
  return { material, paint, move, resize, settle }
}
