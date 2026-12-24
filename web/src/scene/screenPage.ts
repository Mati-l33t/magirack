import { MathUtils, Matrix4, Vector3 } from 'three'
import type { Camera, Object3D } from 'three'
import { signInPlace } from '../state/consoleScreen'
import type { Insets } from '../state/consoleScreen'
import layout from './layout.json'

const { width, height } = layout.console.screen
const pageToSurface = new Matrix4()
const matrix = new Matrix4()
const beginning = new Matrix4()
const point = new Vector3()

/** Least part of the screen that the viewer has to see, from 0 at its edge to 1 straight from the front. */
const SEEN = 0.25

/** Whether the viewer is in front of a surface. */
export function isFacing(surface: Object3D, camera: Camera) {
  surface.worldToLocal(camera.getWorldPosition(point)).normalize()
  return point.z > SEEN
}

/** Where a surface of the size of the screen is in the window. */
export function locateScreen(surface: Object3D, camera: Camera, view: { width: number; height: number }): Insets | null {
  if (!isFacing(surface, camera)) return null
  const across: number[] = []
  const down: number[] = []
  for (const x of [-0.5, 0.5]) {
    for (const y of [-0.5, 0.5]) {
      surface.localToWorld(point.set(x * width, y * height, 0)).project(camera)
      across.push(((point.x + 1) / 2) * view.width)
      down.push(((1 - point.y) / 2) * view.height)
    }
  }
  return {
    top: Math.max(0, Math.min(...down)),
    right: Math.max(0, view.width - Math.max(...across)),
    bottom: Math.max(0, view.height - Math.max(...down)),
    left: Math.max(0, Math.min(...across)),
  }
}

/**
 * Lays an element onto a surface of the scene with the same perspective the camera sees.
 * The sign-in form is on the page before the rack, so it moves there: 0 is where it began, 1 is on the surface.
 */
export function placePage(element: HTMLElement, surface: Object3D, camera: Camera, view: { width: number; height: number }, arrived: number) {
  pageToSurface.makeScale(width / element.offsetWidth, -height / element.offsetHeight, 1).setPosition(-width / 2, height / 2, 0)
  surface.updateWorldMatrix(true, false)
  camera.updateMatrixWorld()
  matrix
    .makeScale(view.width / 2, -view.height / 2, 1)
    .setPosition(view.width / 2, view.height / 2, 0)
    .multiply(camera.projectionMatrix)
    .multiply(camera.matrixWorldInverse)
    .multiply(surface.matrixWorld)
    .multiply(pageToSurface)
    .multiplyScalar(1 / matrix.elements[15])
  // The page is flat, so its depth is left out.
  for (const index of [2, 6, 8, 9, 11, 14]) matrix.elements[index] = 0
  matrix.elements[10] = 1
  if (arrived < 1) {
    const { x, y, scale } = signInPlace(view.width, view.height)
    beginning.makeScale(scale, scale, 1).setPosition(x, y, 0)
    matrix.elements.forEach((value, index) => (matrix.elements[index] = MathUtils.lerp(beginning.elements[index], value, arrived)))
  }
  element.style.transform = `matrix3d(${matrix.elements.join()})`
}
