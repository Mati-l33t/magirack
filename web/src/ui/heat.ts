/** Range of the temperature scales, in degrees Celsius. */
const COOLEST = 20
const HOTTEST = 100

/** Place of a temperature on the scale, from 0 to 1. */
export const heatRatio = (temperature: number) => (temperature - COOLEST) / (HOTTEST - COOLEST)
