package color

import (
	"math"

	"loot/internal/preset"
)

// softLightChannel blends base with blend in [0, 1] using the Pegtop soft-light formula,
// preserving pure black (0) and pure white (1) while gently tinting mid-to-shadow/highlight tones.
func softLightChannel(base, blend float32) float32 {
	b := float64(clamp01(base))
	s := float64(clamp01(blend))
	return clamp01(float32((1.0-2.0*s)*b*b + 2.0*s*b))
}

func blendTint(c RGB, hue, sat, weight float32) RGB {
	if sat <= 0 || weight <= 0 {
		return c
	}

	const maxStrength = 0.65
	alpha := clamp01((sat / 100.0) * maxStrength * weight)
	tint := HSLToRGB(HSL{H: hue, S: 1, L: 0.5})

	return RGB{
		R: c.R*(1-alpha) + softLightChannel(c.R, tint.R)*alpha,
		G: c.G*(1-alpha) + softLightChannel(c.G, tint.G)*alpha,
		B: c.B*(1-alpha) + softLightChannel(c.B, tint.B)*alpha,
	}
}

// ApplySplitToning tints shadows and highlights in sRGB space using the
// SplitToningShadow, SplitToningHighlight, and SplitToningBalance controls.
func ApplySplitToning(c RGB, cg preset.ColorGrading) RGB {
	if cg.Shadows.Saturation <= 0 && cg.Highlights.Saturation <= 0 {
		return c
	}

	luma := clamp01(Luminance(c))
	// Balance in [-100, +100] shifts the shadow/highlight pivot around 0.5.
	pivot := 0.5 - (cg.Balance/100.0)*0.35
	if pivot < 0.1 {
		pivot = 0.1
	} else if pivot > 0.9 {
		pivot = 0.9
	}

	blend := float64(clamp01(cg.Blending / 100.0))
	power := 1.6 - 0.9*blend

	rawShadow := float64(clamp01(1.0 - luma/pivot))
	rawHighlight := float64(clamp01((luma - pivot) / (1.0 - pivot)))
	shadowWeight := float32(math.Pow(rawShadow, power))
	highlightWeight := float32(math.Pow(rawHighlight, power))

	out := c
	out = blendTint(out, cg.Shadows.Hue, cg.Shadows.Saturation, shadowWeight)
	out = blendTint(out, cg.Highlights.Hue, cg.Highlights.Saturation, highlightWeight)
	return out
}

// ApplyColorGradingMidtonesAndGlobal applies the Color Grading Midtones and Global
// color wheels in sRGB space, shaped by ColorGradeBlending (0 to 100).
func ApplyColorGradingMidtonesAndGlobal(c RGB, cg preset.ColorGrading) RGB {
	if cg.Midtones.Saturation <= 0 && cg.Global.Saturation <= 0 {
		return c
	}

	out := c
	if cg.Midtones.Saturation > 0 {
		luma := float64(clamp01(Luminance(out)))
		// Smooth bell peaked at midtones (0.5) and zero at pure black/white.
		bell := 4.0 * luma * (1.0 - luma)
		blend := float64(clamp01(cg.Blending / 100.0))
		power := 1.5 - 0.8*blend
		midWeight := float32(math.Pow(bell, power))
		out = blendTint(out, cg.Midtones.Hue, cg.Midtones.Saturation, midWeight)
	}

	if cg.Global.Saturation > 0 {
		out = blendTint(out, cg.Global.Hue, cg.Global.Saturation, 1.0)
	}
	return out
}

// ApplyColorGradingLuminance applies the per-zone Color Grading luminance sliders
// (Shadows, Midtones, Highlights, Global) in sRGB space.
func ApplyColorGradingLuminance(c RGB, cg preset.ColorGrading) RGB {
	if cg.Shadows.Luminance == 0 && cg.Midtones.Luminance == 0 &&
		cg.Highlights.Luminance == 0 && cg.Global.Luminance == 0 {
		return c
	}

	luma := clamp01(Luminance(c))
	pivot := 0.5 - (cg.Balance/100.0)*0.35
	if pivot < 0.1 {
		pivot = 0.1
	} else if pivot > 0.9 {
		pivot = 0.9
	}

	wShadow := clamp01(1.0 - luma/pivot)
	wHighlight := clamp01((luma - pivot) / (1.0 - pivot))
	wMid := float32(4.0 * float64(luma) * (1.0 - float64(luma)))

	const maxShift = 0.25
	delta := maxShift * (cg.Shadows.Luminance*wShadow +
		cg.Midtones.Luminance*wMid +
		cg.Highlights.Luminance*wHighlight +
		cg.Global.Luminance) / 100.0

	if delta > 0.8 {
		delta = 0.8
	} else if delta < -0.8 {
		delta = -0.8
	}

	shift := func(v float32) float32 {
		v = clamp01(v)
		if delta > 0 {
			return clamp01(v + (1-v)*delta)
		}
		return clamp01(v * (1 + delta))
	}

	return RGB{
		R: shift(c.R),
		G: shift(c.G),
		B: shift(c.B),
	}
}
