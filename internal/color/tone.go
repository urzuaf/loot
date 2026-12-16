package color

import "math"

// Rec. 709 / sRGB luminance weights for linear RGB.
const (
	lumaR = 0.2126
	lumaG = 0.7152
	lumaB = 0.0722
)

// Luminance returns the Rec. 709 luminance of a linear RGB color.
func Luminance(c RGB) float32 {
	return float32(lumaR*float64(c.R) + lumaG*float64(c.G) + lumaB*float64(c.B))
}

// ApplyExposure scales linear RGB light by 2^exposure stops (EV).
func ApplyExposure(c RGB, exposure float32) RGB {
	if exposure == 0 {
		return c
	}
	factor := float32(math.Pow(2, float64(exposure)))
	return RGB{
		R: c.R * factor,
		G: c.G * factor,
		B: c.B * factor,
	}
}

// ApplyToneRecovery adjusts Highlights, Shadows, Whites, and Blacks in linear RGB
// before final [0, 1] clamping so overexposed highlights can still be recovered.
// Blacks additionally applies a smooth black-point toe offset so positive Blacks
// lifts pure black and negative Blacks crushes deep shadows toward 0.
// All sliders are expected in the [-100, +100] range.
func ApplyToneRecovery(c RGB, highlights, shadows, whites, blacks float32) RGB {
	if highlights == 0 && shadows == 0 && whites == 0 && blacks == 0 {
		return c
	}

	y := math.Max(0, float64(Luminance(c)))

	// Perceptual luminance proxy in [0, 1] for smooth tonal region masks.
	p := math.Pow(math.Min(y, 1.0), 1.0/2.2)

	wShadows := (1.0 - p) * (1.0 - p)
	wHighlights := p * p
	wBlacks := (1.0 - p) * (1.0 - p) * (1.0 - p)
	wWhites := p * p * p

	stops := (float64(shadows)/100.0)*1.5*wShadows +
		(float64(highlights)/100.0)*2.0*wHighlights +
		(float64(whites)/100.0)*0.8*wWhites

	factor := float32(math.Pow(2.0, stops))
	out := RGB{
		R: c.R * factor,
		G: c.G * factor,
		B: c.B * factor,
	}

	if blacks != 0 {
		blackShift := float32((float64(blacks) / 100.0) * 0.04 * wBlacks)
		out.R = float32(math.Max(0, float64(out.R+blackShift)))
		out.G = float32(math.Max(0, float64(out.G+blackShift)))
		out.B = float32(math.Max(0, float64(out.B+blackShift)))
	}
	return out
}

// SoftHighlightRollOff smoothly compresses linear RGB values above a shoulder knee
// into [knee, 1.0) using a C1-continuous hyperbolic curve, preserving hue ratios
// and preventing harsh flat-white clipping on high-exposure presets.
func SoftHighlightRollOff(c RGB) RGB {
	const knee = 0.70

	maxC := math.Max(float64(c.R), math.Max(float64(c.G), float64(c.B)))
	if maxC <= knee {
		return c
	}

	excess := maxC - knee
	headroom := 1.0 - knee
	compressed := knee + headroom*(excess/(excess+headroom))
	scale := float32(compressed / maxC)

	return RGB{
		R: c.R * scale,
		G: c.G * scale,
		B: c.B * scale,
	}
}

// ApplyWhiteBalance applies relative Temperature (blue <-> amber) and
// Tint (green <-> magenta) gains in linear RGB while preserving neutral luminance.
// Both sliders are expected in the [-100, +100] range.
func ApplyWhiteBalance(c RGB, temperature, tint float32) RGB {
	if temperature == 0 && tint == 0 {
		return c
	}

	const (
		tempStrength = 0.6
		tintStrength = 0.4
	)

	t := float64(temperature) / 100.0
	ti := float64(tint) / 100.0

	rGain := math.Pow(2, tempStrength*t+0.5*tintStrength*ti)
	gGain := math.Pow(2, -tintStrength*ti)
	bGain := math.Pow(2, -tempStrength*t+0.5*tintStrength*ti)

	// Normalize gains so neutral grays keep the same luminance.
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

// ApplyAbsoluteWhiteBalance applies an absolute Kelvin color temperature (relative
// to 5500K neutral daylight using a mired shift) and absolute tint (-150 to +150)
// in linear RGB. A kelvin value <= 0 with tint == 0 is a no-op.
func ApplyAbsoluteWhiteBalance(c RGB, kelvin, tint float32) RGB {
	if kelvin <= 0 && tint == 0 {
		return c
	}

	var tempEquiv float32
	if kelvin > 0 {
		k := float64(kelvin)
		if k < 2000 {
			k = 2000
		} else if k > 50000 {
			k = 50000
		}
		const refKelvin = 5500.0
		miredShift := (1e6 / refKelvin) - (1e6 / k)
		te := miredShift / 1.5
		if te < -100 {
			te = -100
		} else if te > 100 {
			te = 100
		}
		tempEquiv = float32(te)
	}

	tintEquiv := tint * (100.0 / 150.0)
	if tintEquiv < -100 {
		tintEquiv = -100
	} else if tintEquiv > 100 {
		tintEquiv = 100
	}

	return ApplyWhiteBalance(c, tempEquiv, tintEquiv)
}

// ApplyVibrance boosts or reduces saturation in linear RGB with stronger effect
// on muted colors while protecting already-saturated colors and warm skin tones.
// Vibrance is expected in the [-100, +100] range.
func ApplyVibrance(c RGB, vibrance float32) RGB {
	if vibrance == 0 {
		return c
	}

	maxC := math.Max(float64(c.R), math.Max(float64(c.G), float64(c.B)))
	minC := math.Max(0, math.Min(float64(c.R), math.Min(float64(c.G), float64(c.B))))
	if maxC <= 1e-6 {
		return c
	}

	sat := (maxC - minC) / maxC
	weight := 1.0 - sat

	// Protect warm skin-tone hues (~15..45 deg, centered at 28 deg) on positive boost.
	if vibrance > 0 {
		hsl := RGBToHSL(LinearToSRGB(Clamp01(c)))
		dSkin := hueDistanceDeg(float64(hsl.H), 28.0) / 22.0
		skinProtection := 1.0 - 0.65*math.Exp(-dSkin*dSkin)
		weight *= skinProtection
	}

	effectiveSat := float32(float64(vibrance) * weight)
	return ApplySaturation(c, effectiveSat)
}

// ApplySaturation adjusts color saturation in linear RGB by interpolating
// between the pixel's Rec. 709 luminance gray and its RGB value.
// Saturation is expected in the [-100, +100] range (-100 produces grayscale).
func ApplySaturation(c RGB, saturation float32) RGB {
	if saturation == 0 {
		return c
	}

	factor := 1 + saturation/100.0
	if factor < 0 {
		factor = 0
	}

	y := Luminance(c)
	return RGB{
		R: y + (c.R-y)*factor,
		G: y + (c.G-y)*factor,
		B: y + (c.B-y)*factor,
	}
}

// ApplyContrast applies a smooth, strictly monotonic S-curve around 0.5
// in sRGB (perceptual) space. Contrast is expected in the [-100, +100] range.
func ApplyContrast(c RGB, contrast float32) RGB {
	if contrast == 0 {
		return c
	}

	k := 0.12 * (float64(contrast) / 100.0)
	if k > 0.14 {
		k = 0.14
	} else if k < -0.14 {
		k = -0.14
	}

	apply := func(v float32) float32 {
		fv := float64(clamp01(v))
		return clamp01(float32(fv - k*math.Sin(2.0*math.Pi*fv)))
	}

	return RGB{
		R: apply(c.R),
		G: apply(c.G),
		B: apply(c.B),
	}
}
