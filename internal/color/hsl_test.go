package color

import (
	"testing"

	"loot/internal/preset"
)

func TestRGBHSLRoundTrip(t *testing.T) {
	samples := []RGB{
		{R: 0, G: 0, B: 0},
		{R: 1, G: 1, B: 1},
		{R: 0.5, G: 0.5, B: 0.5},
		{R: 1, G: 0, B: 0},
		{R: 0, G: 1, B: 0},
		{R: 0, G: 0, B: 1},
		{R: 0.85, G: 0.42, B: 0.15},
		{R: 0.2, G: 0.7, B: 0.65},
		{R: 0.6, G: 0.2, B: 0.8},
	}

	for _, c := range samples {
		got := HSLToRGB(RGBToHSL(c))
		if !almostEqualRGB(got, c, 1e-5) {
			t.Errorf("RGB->HSL->RGB(%+v) = %+v", c, got)
		}
	}
}

func TestSampleHSLBands(t *testing.T) {
	ch := preset.HSLChannels{
		Red:     100,
		Orange:  0,
		Magenta: -100,
	}

	if got := sampleHSLBands(0, ch); !almostEqual(float32(got), 100, 1e-4) {
		t.Errorf("sampleHSLBands(0) = %.2f, want 100", got)
	}
	if got := sampleHSLBands(15, ch); !almostEqual(float32(got), 50, 1e-4) {
		t.Errorf("sampleHSLBands(15) = %.2f, want 50 (midpoint Red-Orange)", got)
	}
	// Midpoint between Magenta (315) and Red (360) is 337.5 -> average of -100 and +100 = 0.
	if got := sampleHSLBands(337.5, ch); !almostEqual(float32(got), 0, 1e-4) {
		t.Errorf("sampleHSLBands(337.5) = %.2f, want 0 (wrap-around midpoint)", got)
	}
}

func TestApplyHSLHue(t *testing.T) {
	// Pure red (H=0) with Red=+100 should rotate +30 deg toward orange (G increases).
	red := RGB{R: 1, G: 0, B: 0}
	shifted := ApplyHSLHue(red, preset.HSLChannels{Red: 100})
	shiftedHSL := RGBToHSL(shifted)
	if !almostEqual(shiftedHSL.H, 30, 0.5) {
		t.Errorf("ApplyHSLHue(red, +100) hue = %.2f, want ~30", shiftedHSL.H)
	}

	// Neutral gray should remain untouched.
	gray := RGB{R: 0.5, G: 0.5, B: 0.5}
	if got := ApplyHSLHue(gray, preset.HSLChannels{Red: 100, Blue: -100}); !almostEqualRGB(got, gray, 1e-6) {
		t.Errorf("ApplyHSLHue(gray) = %+v, want unchanged gray", got)
	}

	// Zero channels should be an exact identity.
	sample := RGB{R: 0.3, G: 0.6, B: 0.9}
	if got := ApplyHSLHue(sample, preset.HSLChannels{}); !almostEqualRGB(got, sample, 1e-6) {
		t.Errorf("ApplyHSLHue(zero) = %+v, want identity %+v", got, sample)
	}
}

func TestApplyHSLSaturation(t *testing.T) {
	// Pure green (H=120) with Green=-100 should become completely gray (R=G=B).
	green := RGB{R: 0.2, G: 0.8, B: 0.2}
	desat := ApplyHSLSaturation(green, preset.HSLChannels{Green: -100})
	if !almostEqual(desat.R, desat.G, 1e-5) || !almostEqual(desat.G, desat.B, 1e-5) {
		t.Errorf("ApplyHSLSaturation(green, -100) = %+v, want gray", desat)
	}

	// Adjusting Green should leave pure Blue (H=240) untouched.
	blue := RGB{R: 0.2, G: 0.2, B: 0.8}
	if got := ApplyHSLSaturation(blue, preset.HSLChannels{Green: -100}); !almostEqualRGB(got, blue, 1e-5) {
		t.Errorf("ApplyHSLSaturation(blue, Green=-100) = %+v, want unchanged %+v", got, blue)
	}

	// Positive saturation on a muted red should increase its HSL saturation.
	mutedRed := RGB{R: 0.65, G: 0.45, B: 0.45}
	boosted := ApplyHSLSaturation(mutedRed, preset.HSLChannels{Red: 50})
	if RGBToHSL(boosted).S <= RGBToHSL(mutedRed).S {
		t.Errorf("ApplyHSLSaturation(mutedRed, +50) should boost saturation: got %+v", boosted)
	}
}

func TestApplyHSLLuminance(t *testing.T) {
	blue := RGB{R: 0.1, G: 0.2, B: 0.9}
	darker := ApplyHSLLuminance(blue, preset.HSLChannels{Blue: -50})
	lighter := ApplyHSLLuminance(blue, preset.HSLChannels{Blue: 50})

	if RGBToHSL(darker).L >= RGBToHSL(blue).L {
		t.Errorf("ApplyHSLLuminance(blue, -50) should darken blue, got %+v", darker)
	}
	if RGBToHSL(lighter).L <= RGBToHSL(blue).L {
		t.Errorf("ApplyHSLLuminance(blue, +50) should brighten blue, got %+v", lighter)
	}

	// Neutral gray should stay unchanged.
	gray := RGB{R: 0.5, G: 0.5, B: 0.5}
	if got := ApplyHSLLuminance(gray, preset.HSLChannels{Blue: -100, Red: 100}); !almostEqualRGB(got, gray, 1e-6) {
		t.Errorf("ApplyHSLLuminance(gray) = %+v, want unchanged", got)
	}
}

func TestApplyHSL_UsesOriginalHueForSatAndLum(t *testing.T) {
	// Pure orange (H=30): rotating Orange Hue by +100 shifts it to Yellow (H=60).
	// Setting Yellow Saturation = -100 while Orange Saturation = 0 must NOT desaturate
	// this originally-orange pixel when evaluated in a single pass on original hue H0.
	orange := HSLToRGB(HSL{H: 30, S: 0.8, L: 0.5})
	hslCfg := preset.HSL{
		Hue:        preset.HSLChannels{Orange: 100},
		Saturation: preset.HSLChannels{Yellow: -100},
	}

	got := ApplyHSL(orange, hslCfg)
	gotHSL := RGBToHSL(got)
	if !almostEqual(gotHSL.H, 60, 1.0) {
		t.Errorf("expected orange shifted to ~60 deg yellow, got H=%.2f", gotHSL.H)
	}
	if gotHSL.S < 0.7 {
		t.Errorf("saturation should use original hue (Orange=0), not shifted hue (Yellow=-100); got S=%.3f", gotHSL.S)
	}
}
