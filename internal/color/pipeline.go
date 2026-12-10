package color

import "hpa/internal/preset"

// BuildPipeline returns a sRGB -> sRGB color transform function configured
// from the given Preset. Passing nil returns an identity transform.
func BuildPipeline(p *preset.Preset) func(RGB) RGB {
	if p == nil {
		return func(c RGB) RGB { return c }
	}

	cfg := *p
	primaryMat := NewPrimaryMatrix(cfg.Calibration)
	curve := NewToneCurve(cfg.Tone.Curve)
	curveR := NewToneCurve(cfg.Tone.CurveRed)
	curveG := NewToneCurve(cfg.Tone.CurveGreen)
	curveB := NewToneCurve(cfg.Tone.CurveBlue)
	hasHighlightBoost := cfg.Tone.Exposure > 0 || cfg.Tone.Highlights > 0 ||
		cfg.Tone.Whites > 0 || cfg.Tone.Shadows > 0

	return func(in RGB) RGB {
		// Linear-light stage.
		c := SRGBToLinear(in)
		c = ApplyAbsoluteWhiteBalance(c, cfg.WhiteBalance.Kelvin, cfg.WhiteBalance.AbsoluteTint)
		c = ApplyWhiteBalance(c, cfg.WhiteBalance.Temperature, cfg.WhiteBalance.Tint)
		c = ApplyShadowTint(c, cfg.Calibration.ShadowTint)
		c = primaryMat.Apply(c)
		c = ApplyExposure(c, cfg.Tone.Exposure)
		c = ApplyToneRecovery(c, cfg.Tone.Highlights, cfg.Tone.Shadows, cfg.Tone.Whites, cfg.Tone.Blacks)
		c = ApplyVibrance(c, cfg.Color.Vibrance)
		c = ApplySaturation(c, cfg.Color.Saturation)
		if hasHighlightBoost {
			c = SoftHighlightRollOff(c)
		}
		c = Clamp01(c)

		// Perceptual (sRGB) stage.
		c = LinearToSRGB(c)
		c = ApplyContrast(c, cfg.Tone.Contrast)
		c = ApplyParametricCurve(c, cfg.Tone.Parametric)
		c = curve.Apply(c)
		c = ApplyChannelCurves(c, curveR, curveG, curveB)
		c = ApplyHSLHue(c, cfg.HSL.Hue)
		c = ApplyHSLSaturation(c, cfg.HSL.Saturation)
		c = ApplyHSLLuminance(c, cfg.HSL.Luminance)
		c = ApplyPointColors(c, cfg.Color.PointColors)
		c = ApplyGrayscale(c, cfg.Color.Grayscale, cfg.Color.GrayMixer)
		c = ApplySplitToning(c, cfg.ColorGrading)
		c = ApplyColorGradingMidtonesAndGlobal(c, cfg.ColorGrading)
		c = ApplyColorGradingLuminance(c, cfg.ColorGrading)
		return Clamp01(c)
	}
}
