import { CatmullRomCurve3, TubeGeometry, Vector3 } from 'three'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'
import type { Position } from './parts'

export const curveThrough = (points: Position[]) => new CatmullRomCurve3(points.map((point) => new Vector3(...point)), false, 'centripetal')

export const tube = (curve: CatmullRomCurve3, segments: number, radius: number, sides: number) => new TubeGeometry(curve, segments, radius, sides)

/** Several cables as one shape, which is drawn at once. */
export function bundle(routes: Position[][], radius: number) {
  const tubes = routes.map((points) => tube(curveThrough(points), points.length * 8, radius, 8))
  return tubes.length > 0 ? mergeGeometries(tubes) : null
}
