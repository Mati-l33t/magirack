import { HalfFloatType, WebGLRenderTarget } from 'three'
import type { Camera, Scene, WebGLRenderer } from 'three'

/** Starts to prepare all shaders of a scene, for the buffer that the effects draw into. */
export function compileFor(gl: WebGLRenderer, scene: Scene, camera: Camera) {
  const buffer = new WebGLRenderTarget(1, 1, { type: HalfFloatType })
  gl.setRenderTarget(buffer)
  gl.compile(scene, camera)
  gl.setRenderTarget(null)
  buffer.dispose()
}

/** Whether the graphics card has finished them. */
export const shadersReady = (gl: WebGLRenderer) =>
  ((gl.info.programs ?? []) as unknown as { isReady: () => boolean }[]).every((program) => program.isReady())
