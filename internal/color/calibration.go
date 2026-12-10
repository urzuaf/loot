package color

import "math"

// ApplyShadowTint shifts the green <-> magenta tint specifically in the shadows
// of a linear RGB color (-100 = green, +100 = magenta), leaving highlights intact.
func ApplyShadowTint(c RGB, shadowTint float32) RGB {
	if shadowTint == 0 {
		return c
	}

	y := float64(Luminance(c))
	if y <= 0 {
		return c
	}

	// Smooth shadow mask: strong near darks, zero near whites.
	p := math.Pow(math.Min(y, 1.0), 1.0/2.2)
	wShadow := (1.0 - p) * (1.0 - p)
	if wShadow < 1e-5 {
		return c
	}

	const tintStrength = 0.35
	ti := (float64(shadowTint) / 100.0) * wShadow

	rGain := math.Pow(2, 0.5*tintStrength*ti)
	gGain := math.Pow(2, -tintStrength*ti)
	bGain := math.Pow(2, 0.5*tintStrength*ti)

	lumGain := lumaR*rGain + lumaG*gGain + lumaB*bGain
	rGain /= lumGain
	gGain /= lumGain
	bGain /= lumGain

	return RGB{
		R: c.R * float32(rGain),
		G: c.G * float32(gGain),
		B: c.B * float32(bGain),
	}
}
