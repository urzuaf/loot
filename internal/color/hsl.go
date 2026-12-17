package color

import (
	"math"

	"loot/internal/preset"
)

// HSL represents a color in Hue [0, 360), Saturation [0, 1], Lightness [0, 1].
type HSL struct {
	H, S, L float32
}

// Hue centers (in degrees) for the 8 Lightroom HSL color bands.
var hslBandCenters = [8]float64{
	0,   // Red
	30,  // Orange
	60,  // Yellow
	120, // Green
	180, // Aqua
	240, // Blue
	270, // Purple
	315, // Magenta
}

// RGBToHSL converts an sRGB color in [0, 1] to HSL.
func RGBToHSL(c RGB) HSL {
	r := float64(clamp01(c.R))
	g := float64(clamp01(c.G))
	b := float64(clamp01(c.B))

	maxC := math.Max(r, math.Max(g, b))
	minC := math.Min(r, math.Min(g, b))
	delta := maxC - minC
	l := 0.5 * (maxC + minC)

	if delta < 1e-7 {
		return HSL{H: 0, S: 0, L: float32(l)}
	}

	var s float64
	if l < 0.5 {
		s = delta / (maxC + minC)
	} else {
		s = delta / (2.0 - maxC - minC)
	}

	var h float64
	switch maxC {
	case r:
		h = (g - b) / delta
		if g < b {
			h += 6.0
		}
	case g:
		h = (b-r)/delta + 2.0
	default:
		h = (r-g)/delta + 4.0
	}
	h *= 60.0

	return HSL{
		H: float32(wrapHue(h)),
		S: float32(s),
		L: float32(l),
	}
}

// HSLToRGB converts an HSL color back to sRGB in [0, 1].
func HSLToRGB(hsl HSL) RGB {
	h := wrapHue(float64(hsl.H)) / 360.0
	s := float64(clamp01(hsl.S))
	l := float64(clamp01(hsl.L))

	if s < 1e-7 {
		v := float32(l)
		return RGB{R: v, G: v, B: v}
	}

	var q float64
	if l < 0.5 {
		q = l * (1.0 + s)
	} else {
		q = l + s - l*s
	}
	p := 2.0*l - q

	return RGB{
		R: clamp01(float32(hueToChannel(p, q, h+1.0/3.0))),
		G: clamp01(float32(hueToChannel(p, q, h))),
		B: clamp01(float32(hueToChannel(p, q, h-1.0/3.0))),
	}
}

func hueToChannel(p, q, t float64) float64 {
	if t < 0 {
		t += 1
	}
	if t > 1 {
		t -= 1
	}
	switch {
	case t < 1.0/6.0:
		return p + (q-p)*6.0*t
	case t < 0.5:
		return q
	case t < 2.0/3.0:
		return p + (q-p)*(2.0/3.0-t)*6.0
	default:
		return p
	}
}

func wrapHue(deg float64) float64 {
	deg = math.Mod(deg, 360.0)
	if deg < 0 {
		deg += 360.0
	}
	return deg
}

// sampleHSLBands linearly interpolates the 8 color band sliders at hueDeg in [0, 360).
func sampleHSLBands(hueDeg float64, ch preset.HSLChannels) float64 {
	vals := [8]float64{
		float64(ch.Red),
		float64(ch.Orange),
		float64(ch.Yellow),
		float64(ch.Green),
		float64(ch.Aqua),
		float64(ch.Blue),
		float64(ch.Purple),
		float64(ch.Magenta),
	}

	h := wrapHue(hueDeg)
	for i := 0; i < 8; i++ {
		c0 := hslBandCenters[i]
		next := (i + 1) % 8
		c1 := hslBandCenters[next]
		if next == 0 {
			c1 = 360.0
		}
		if h >= c0 && h < c1 {
			t := (h - c0) / (c1 - c0)
			return vals[i]*(1.0-t) + vals[next]*t
		}
	}
	return vals[0]
}

// ApplyHSLHue shifts the hue of an sRGB color according to the 8-band HSL Hue sliders.
// Each slider is in [-100, +100], mapping to up to +/-30 degrees of hue rotation.
func ApplyHSLHue(c RGB, hue preset.HSLChannels) RGB {
	if hue.IsZero() {
		return c
	}

	hsl := RGBToHSL(c)
	if hsl.S < 1e-5 {
		return c
	}

	const maxHueShiftDeg = 30.0
	shift := (sampleHSLBands(float64(hsl.H), hue) / 100.0) * maxHueShiftDeg
	hsl.H = float32(wrapHue(float64(hsl.H) + shift))
	return HSLToRGB(hsl)
}

// ApplyHSLSaturation scales the saturation of an sRGB color according to the
// 8-band HSL Saturation sliders (-100 to +100). At -100 a color band becomes gray.
func ApplyHSLSaturation(c RGB, sat preset.HSLChannels) RGB {
	if sat.IsZero() {
		return c
	}

	hsl := RGBToHSL(c)
	if hsl.S < 1e-5 {
		return c
	}

	factor := 1.0 + sampleHSLBands(float64(hsl.H), sat)/100.0
	if factor < 0 {
		factor = 0
	}
	hsl.S = clamp01(float32(float64(hsl.S) * factor))
	return HSLToRGB(hsl)
}

// ApplyHSLLuminance shifts the lightness of an sRGB color according to the
// 8-band HSL Luminance sliders (-100 to +100), weighted by pixel saturation
// so neutral grays remain unaffected.
func ApplyHSLLuminance(c RGB, lum preset.HSLChannels) RGB {
	if lum.IsZero() {
		return c
	}

	hsl := RGBToHSL(c)
	if hsl.S < 1e-5 {
		return c
	}

	const strength = 0.45
	amount := (sampleHSLBands(float64(hsl.H), lum) / 100.0) * strength * float64(hsl.S)
	l := float64(hsl.L)
	if amount > 0 {
		l = l + (1.0-l)*amount
	} else {
		l = l * (1.0 + amount)
	}
	hsl.L = clamp01(float32(l))
	return HSLToRGB(hsl)
}

// ApplyHSL applies 8-band Hue, Saturation, and Luminance adjustments in a single
// RGB -> HSL -> RGB pass, sampling all three bands from the pixel's original hue H0
// (matching Lightroom behavior and avoiding hue-shift cross-talk).
func ApplyHSL(c RGB, cfg preset.HSL) RGB {
	if cfg.Hue.IsZero() && cfg.Saturation.IsZero() && cfg.Luminance.IsZero() {
		return c
	}

	hsl := RGBToHSL(c)
	if hsl.S < 1e-5 {
		return c
	}

	origH := float64(hsl.H)
	origS := float64(hsl.S)
	h := origH
	s := origS
	l := float64(hsl.L)

	if !cfg.Hue.IsZero() {
		const maxHueShiftDeg = 30.0
		shift := (sampleHSLBands(origH, cfg.Hue) / 100.0) * maxHueShiftDeg
		h = wrapHue(h + shift)
	}

	if !cfg.Saturation.IsZero() {
		factor := 1.0 + sampleHSLBands(origH, cfg.Saturation)/100.0
		if factor < 0 {
			factor = 0
		}
		s = math.Min(1.0, math.Max(0.0, s*factor))
	}

	if !cfg.Luminance.IsZero() {
		const strength = 0.45
		amount := (sampleHSLBands(origH, cfg.Luminance) / 100.0) * strength * origS
		if amount > 0 {
			l = l + (1.0-l)*amount
		} else {
			l = l * (1.0 + amount)
		}
		l = math.Min(1.0, math.Max(0.0, l))
	}

	return HSLToRGB(HSL{
		H: float32(h),
		S: float32(s),
		L: float32(l),
	})
}
