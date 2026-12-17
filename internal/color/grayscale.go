package color

import "loot/internal/preset"

// ApplyGrayscale converts an sRGB color to Black & White when enabled,
// computing physically accurate linear Rec. 709 luminance before encoding back
// to sRGB and modulating each color band via the 8-band GrayMixer.
func ApplyGrayscale(c RGB, enabled bool, mixer preset.HSLChannels) RGB {
	if !enabled {
		return c
	}

	linLuma := clamp01(Luminance(SRGBToLinear(c)))
	y := float64(LinearToSRGBChannel(linLuma))
	if !mixer.IsZero() {
		hsl := RGBToHSL(c)
		if hsl.S > 1e-5 {
			const strength = 0.45
			delta := (sampleHSLBands(float64(hsl.H), mixer) / 100.0) * strength * float64(hsl.S)
			if delta > 0 {
				y = y + (1.0-y)*delta
			} else {
				y = y * (1.0 + delta)
			}
		}
	}

	g := clamp01(float32(y))
	return RGB{R: g, G: g, B: g}
}
