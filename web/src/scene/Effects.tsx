import { Bloom, EffectComposer, N8AO, SMAA, ToneMapping, Vignette } from '@react-three/postprocessing'
import { BloomEffect, ToneMappingMode } from 'postprocessing'
import type { VignetteEffect } from 'postprocessing'
import { useLayoutEffect, useMemo, useRef } from 'react'
import type { Theme } from '../state/app'

/** Brightest light that counts for the glow. */
const BRIGHTEST = '1.4'

/**
 * The glow spreads light over the whole picture. A single pixel without a valid colour, which graphics cards
 * can leave at thin edges, would black out the page for a moment, and a sparkling edge would make it flicker.
 */
function steady({ luminanceMaterial: material }: BloomEffect) {
  // An invalid value fails every comparison, but passes through min and max.
  const valid = (channel: string) => `texel.${channel} >= 0.0 ? min(texel.${channel}, ${BRIGHTEST}) : 0.0`
  material.fragmentShader = material.fragmentShader.replace(
    'float l=',
    `texel = vec4(${valid('r')}, ${valid('g')}, ${valid('b')}, 1.0); float l=`,
  )
  material.needsUpdate = true
}

/** Strength of each effect. The light theme has no glow. */
const STRENGTH = {
  dark: { glow: 0.4, corners: 0.55, contact: 2.2 },
  light: { glow: 0, corners: 0.2, contact: 2.8 },
} satisfies Record<Theme, Record<string, number>>

interface Parts {
  bloom: BloomEffect | null
  vignette: VignetteEffect | null
  occlusion: { configuration: { intensity: number } } | null
}

function tune({ bloom, vignette, occlusion }: Parts, theme: Theme) {
  const { glow, corners, contact } = STRENGTH[theme]
  if (bloom) {
    bloom.intensity = glow
    // Without a glow there is no need to work it out.
    bloom.update = glow > 0 ? BloomEffect.prototype.update : () => undefined
  }
  if (vignette) vignette.darkness = corners
  if (occlusion) occlusion.configuration.intensity = contact
}

/** The effects are the same in both themes, because the page would stand still while others are prepared. */
export function Effects({ theme, detailed }: { theme: Theme; detailed: boolean }) {
  const parts = useRef<Parts>({ bloom: null, vignette: null, occlusion: null })
  const shown = useRef(theme)

  // The same element each time keeps the composer from building its passes again.
  const passes = useMemo(() => {
    // The composer makes its effects later than the page, so each one gets its strength when it arrives.
    const keep = (part: Partial<Parts>) => tune(Object.assign(parts.current, part), shown.current)
    return (
      <EffectComposer multisampling={detailed ? 4 : 0}>
        {detailed ? <N8AO ref={(occlusion) => keep({ occlusion })} halfRes aoRadius={0.55} distanceFalloff={0.6} /> : <></>}
        <Bloom
          ref={(bloom: BloomEffect | null) => {
            if (bloom) steady(bloom)
            keep({ bloom })
          }}
          mipmapBlur
          luminanceThreshold={0.92}
          luminanceSmoothing={0.1}
          radius={0.6}
        />
        <ToneMapping mode={ToneMappingMode.NEUTRAL} />
        <Vignette ref={(vignette: VignetteEffect | null) => keep({ vignette })} offset={0.25} />
        {detailed ? <></> : <SMAA />}
      </EffectComposer>
    )
  }, [detailed])

  useLayoutEffect(() => {
    shown.current = theme
    tune(parts.current, theme)
  }, [theme])

  return passes
}
