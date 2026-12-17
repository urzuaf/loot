package color

import (
	"math"
	"testing"

	"loot/internal/preset"
)

func almostEqual(a, b, eps float32) bool {
	return math.Abs(float64(a-b)) <= float64(eps)
}

func almostEqualRGB(a, b RGB, eps float32) bool {
	return almostEqual(a.R, b.R, eps) &&
		almostEqual(a.G, b.G, eps) &&
		almostEqual(a.B, b.B, eps)
}

func TestSRGBLinearRoundTrip(t *testing.T) {
	samples := []float32{0, 0.01, 0.04045, 0.1, 0.18, 0.5, 0.75, 1.0}
	for _, s := range samples {
		lin := SRGBToLinearChannel(s)
		back := LinearToSRGBChannel(lin)
		if !almostEqual(back, s, 1e-5) {
			t.Errorf("round-trip failed for %.5f: linear=%.6f back=%.6f", s, lin, back)
		}
	}
}

func TestSRGBMidpointInLinear(t *testing.T) {
	got := SRGBToLinearChannel(0.5)
	const want = 0.214041
	if !almostEqual(got, want, 1e-4) {
		t.Errorf("SRGBToLinearChannel(0.5) = %.6f, want ~%.6f", got, want)
	}
}

func TestApplyExposure(t *testing.T) {
	in := RGB{R: 0.2, G: 0.3, B: 0.4}

	if got := ApplyExposure(in, 0); !almostEqualRGB(got, in, 1e-6) {
		t.Errorf("Exposure 0 = %+v, want %+v", got, in)
	}

	wantPlus1 := RGB{R: 0.4, G: 0.6, B: 0.8}
	if got := ApplyExposure(in, 1); !almostEqualRGB(got, wantPlus1, 1e-6) {
		t.Errorf("Exposure +1 = %+v, want %+v", got, wantPlus1)
	}

	wantMinus1 := RGB{R: 0.1, G: 0.15, B: 0.2}
	if got := ApplyExposure(in, -1); !almostEqualRGB(got, wantMinus1, 1e-6) {
		t.Errorf("Exposure -1 = %+v, want %+v", got, wantMinus1)
	}
}

func TestApplyWhiteBalance(t *testing.T) {
	gray := RGB{R: 0.5, G: 0.5, B: 0.5}

	if got := ApplyWhiteBalance(gray, 0, 0); !almostEqualRGB(got, gray, 1e-6) {
		t.Errorf("Neutral WB = %+v, want %+v", got, gray)
	}

	warm := ApplyWhiteBalance(gray, 50, 0)
	if warm.R <= warm.B {
		t.Errorf("Warm WB should boost red over blue, got %+v", warm)
	}
	if !almostEqual(Luminance(warm), Luminance(gray), 1e-5) {
		t.Errorf("Warm WB should preserve gray luminance: got %.6f, want %.6f", Luminance(warm), Luminance(gray))
	}

	cool := ApplyWhiteBalance(gray, -50, 0)
	if cool.B <= cool.R {
		t.Errorf("Cool WB should boost blue over red, got %+v", cool)
	}

	magenta := ApplyWhiteBalance(gray, 0, 50)
	if magenta.G >= magenta.R || magenta.G >= magenta.B {
		t.Errorf("Positive tint should shift toward magenta (lower green), got %+v", magenta)
	}

	green := ApplyWhiteBalance(gray, 0, -50)
	if green.G <= green.R || green.G <= green.B {
		t.Errorf("Negative tint should shift toward green (higher green), got %+v", green)
	}
}

func TestApplySaturation(t *testing.T) {
	in := RGB{R: 0.8, G: 0.3, B: 0.1}
	inLuma := Luminance(in)

	if got := ApplySaturation(in, 0); !almostEqualRGB(got, in, 1e-6) {
		t.Errorf("Saturation 0 = %+v, want %+v", got, in)
	}

	bw := ApplySaturation(in, -100)
	wantBW := RGB{R: inLuma, G: inLuma, B: inLuma}
	if !almostEqualRGB(bw, wantBW, 1e-6) {
		t.Errorf("Saturation -100 = %+v, want grayscale %+v", bw, wantBW)
	}

	boosted := ApplySaturation(in, 50)
	if boosted.R <= in.R || boosted.B >= in.B {
		t.Errorf("Saturation +50 should push channels away from luma, got %+v from %+v", boosted, in)
	}
	if !almostEqual(Luminance(boosted), inLuma, 1e-5) {
		t.Errorf("Saturation +50 should preserve luminance: got %.6f, want %.6f", Luminance(boosted), inLuma)
	}
}

func TestBuildPipeline_Identity(t *testing.T) {
	samples := []RGB{
		{R: 0, G: 0, B: 0},
		{R: 0.2, G: 0.5, B: 0.8},
		{R: 0.5, G: 0.5, B: 0.5},
		{R: 1, G: 1, B: 1},
	}

	neutral := BuildPipeline(&preset.Preset{})
	nilPipe := BuildPipeline(nil)

	for _, c := range samples {
		if got := neutral(c); !almostEqualRGB(got, c, 1e-5) {
			t.Errorf("neutral pipeline(%+v) = %+v, want identity", c, got)
		}
		if got := nilPipe(c); !almostEqualRGB(got, c, 1e-6) {
			t.Errorf("nil pipeline(%+v) = %+v, want identity", c, got)
		}
	}
}

func TestApplyContrast(t *testing.T) {
	mid := RGB{R: 0.5, G: 0.5, B: 0.5}
	if got := ApplyContrast(mid, 50); !almostEqualRGB(got, mid, 1e-5) {
		t.Errorf("Contrast should keep 0.5 fixed, got %+v", got)
	}

	shadow := RGB{R: 0.25, G: 0.25, B: 0.25}
	highlight := RGB{R: 0.75, G: 0.75, B: 0.75}
	if got := ApplyContrast(shadow, 50); got.R >= shadow.R {
		t.Errorf("Positive contrast should darken shadows, got %+v", got)
	}
	if got := ApplyContrast(highlight, 50); got.R <= highlight.R {
		t.Errorf("Positive contrast should brighten highlights, got %+v", got)
	}
}

func TestApplyToneRecovery(t *testing.T) {
	bright := RGB{R: 1.5, G: 1.5, B: 1.5}
	recovered := ApplyToneRecovery(bright, -60, 0, 0, 0)
	if recovered.R >= bright.R {
		t.Errorf("Negative highlights should pull down bright values, got %+v", recovered)
	}

	dark := RGB{R: 0.05, G: 0.05, B: 0.05}
	lifted := ApplyToneRecovery(dark, 0, 80, 0, 0)
	if lifted.R <= dark.R {
		t.Errorf("Positive shadows should lift dark values, got %+v", lifted)
	}
}

func TestApplyVibrance(t *testing.T) {
	muted := RGB{R: 0.55, G: 0.5, B: 0.45}
	vivid := RGB{R: 0.9, G: 0.1, B: 0.05}

	mutedOut := ApplyVibrance(muted, 50)
	vividOut := ApplyVibrance(vivid, 50)

	mutedDelta := math.Abs(float64(mutedOut.R - muted.R))
	vividDelta := math.Abs(float64(vividOut.R - vivid.R))
	if mutedDelta <= 0 {
		t.Errorf("Vibrance should boost muted colors, got %+v", mutedOut)
	}
	if vividDelta >= mutedDelta*2 {
		t.Errorf("Vibrance should protect already-vivid colors relative to muted ones")
	}
}

func TestToneCurve_MatteLook(t *testing.T) {
	tc := NewToneCurve([]preset.CurvePoint{
		{X: 0, Y: 9.0 / 255.0},
		{X: 65.0 / 255.0, Y: 65.0 / 255.0},
		{X: 192.0 / 255.0, Y: 192.0 / 255.0},
		{X: 1, Y: 238.0 / 255.0},
	})

	if got := tc.Eval(0); !almostEqual(got, 9.0/255.0, 1e-4) {
		t.Errorf("tc.Eval(0) = %.5f, want %.5f", got, 9.0/255.0)
	}
	if got := tc.Eval(1); !almostEqual(got, 238.0/255.0, 1e-4) {
		t.Errorf("tc.Eval(1) = %.5f, want %.5f", got, 238.0/255.0)
	}
	if got := tc.Eval(0.5); !almostEqual(got, 0.5, 1e-2) {
		t.Errorf("tc.Eval(0.5) = %.5f, want ~0.5", got)
	}

	// Verify strict monotonicity across [0, 1].
	prev := float32(-1)
	for i := 0; i <= 100; i++ {
		x := float32(i) / 100.0
		y := tc.Eval(x)
		if y < prev {
			t.Fatalf("ToneCurve is not monotonic at x=%.2f: %.5f < %.5f", x, y, prev)
		}
		prev = y
	}
}

func TestApplyChannelCurves(t *testing.T) {
	red := NewToneCurve([]preset.CurvePoint{{X: 0, Y: 0.1}, {X: 1, Y: 1}})
	blue := NewToneCurve([]preset.CurvePoint{{X: 0, Y: 0.2}, {X: 1, Y: 0.8}})

	// Black should pick up the lifted red and blue black points; nil green stays 0.
	gotBlack := ApplyChannelCurves(RGB{R: 0, G: 0, B: 0}, red, nil, blue)
	wantBlack := RGB{R: 0.1, G: 0, B: 0.2}
	if !almostEqualRGB(gotBlack, wantBlack, 1e-4) {
		t.Errorf("ApplyChannelCurves(black) = %+v, want %+v", gotBlack, wantBlack)
	}

	// White should have blue pulled down to 0.8 (warmer highlights).
	gotWhite := ApplyChannelCurves(RGB{R: 1, G: 1, B: 1}, red, nil, blue)
	wantWhite := RGB{R: 1, G: 1, B: 0.8}
	if !almostEqualRGB(gotWhite, wantWhite, 1e-4) {
		t.Errorf("ApplyChannelCurves(white) = %+v, want %+v", gotWhite, wantWhite)
	}
}

func TestSoftHighlightRollOff(t *testing.T) {
	// Below knee (0.70), colors pass through untouched.
	mid := RGB{R: 0.5, G: 0.4, B: 0.3}
	if got := SoftHighlightRollOff(mid); !almostEqualRGB(got, mid, 1e-6) {
		t.Errorf("below knee should be untouched: got %+v, want %+v", got, mid)
	}

	// Overexposed highlights should compress smoothly below 1.0 and stay ordered.
	h1 := SoftHighlightRollOff(RGB{R: 1.5, G: 1.5, B: 1.5})
	h2 := SoftHighlightRollOff(RGB{R: 3.5, G: 3.5, B: 3.5})
	if h1.R >= 1.0 || h2.R >= 1.0 {
		t.Errorf("roll-off should stay below 1.0: h1=%+v h2=%+v", h1, h2)
	}
	if h2.R <= h1.R {
		t.Errorf("roll-off should preserve highlight ordering (detail): h1=%.4f h2=%.4f", h1.R, h2.R)
	}
}

func TestApplyParametricCurve(t *testing.T) {
	shadow := RGB{R: 0.25, G: 0.25, B: 0.25}
	highlight := RGB{R: 0.75, G: 0.75, B: 0.75}

	pc := preset.ParametricCurve{
		Shadows:        50,
		Highlights:     -50,
		ShadowSplit:    25,
		MidtoneSplit:   50,
		HighlightSplit: 75,
	}

	if got := ApplyParametricCurve(shadow, pc); got.R <= shadow.R {
		t.Errorf("positive ParametricShadows should lift 0.25, got %+v", got)
	}
	if got := ApplyParametricCurve(highlight, pc); got.R >= highlight.R {
		t.Errorf("negative ParametricHighlights should lower 0.75, got %+v", got)
	}
	if got := ApplyParametricCurve(RGB{0, 0, 0}, pc); !almostEqualRGB(got, RGB{0, 0, 0}, 1e-6) {
		t.Errorf("parametric curve should keep black anchored, got %+v", got)
	}
	if got := ApplyParametricCurve(RGB{1, 1, 1}, pc); !almostEqualRGB(got, RGB{1, 1, 1}, 1e-6) {
		t.Errorf("parametric curve should keep white anchored, got %+v", got)
	}
}

func TestApplyAbsoluteWhiteBalance(t *testing.T) {
	gray := RGB{R: 0.5, G: 0.5, B: 0.5}

	// Unset (0) and 5500K neutral daylight are exact identities.
	if got := ApplyAbsoluteWhiteBalance(gray, 0, 0); !almostEqualRGB(got, gray, 1e-6) {
		t.Errorf("unset Kelvin WB = %+v, want identity", got)
	}
	if got := ApplyAbsoluteWhiteBalance(gray, 5500, 0); !almostEqualRGB(got, gray, 1e-5) {
		t.Errorf("5500K daylight WB = %+v, want identity", got)
	}

	// Higher Kelvin (7500K) warms the image (R > B); lower Kelvin (3500K) cools it (B > R).
	warm := ApplyAbsoluteWhiteBalance(gray, 7500, 0)
	if warm.R <= warm.B {
		t.Errorf("7500K should warm image (R > B), got %+v", warm)
	}
	cool := ApplyAbsoluteWhiteBalance(gray, 3500, 0)
	if cool.B <= cool.R {
		t.Errorf("3500K should cool image (B > R), got %+v", cool)
	}
}

func TestApplyToneRecovery_BlacksPointShift(t *testing.T) {
	// Positive Blacks should lift even pure black (0, 0, 0) slightly.
	liftedBlack := ApplyToneRecovery(RGB{0, 0, 0}, 0, 0, 0, 80)
	if liftedBlack.R <= 0.005 {
		t.Errorf("Blacks=+80 should lift pure black above 0.005, got %+v", liftedBlack)
	}

	// Negative Blacks should crush deep darks toward 0.
	deepDark := RGB{R: 0.02, G: 0.02, B: 0.02}
	crushed := ApplyToneRecovery(deepDark, 0, 0, 0, -80)
	if crushed.R >= 0.005 {
		t.Errorf("Blacks=-80 should crush deep dark 0.02 below 0.005, got %+v", crushed)
	}
}

func TestApplyVibrance_ProtectsSkinTones(t *testing.T) {
	// Construct a muted skin-tone orange (H~28) and a muted blue (H~210) with equal saturation.
	skin := SRGBToLinear(HSLToRGB(HSL{H: 28, S: 0.35, L: 0.55}))
	blue := SRGBToLinear(HSLToRGB(HSL{H: 210, S: 0.35, L: 0.55}))

	skinOut := ApplyVibrance(skin, 80)
	blueOut := ApplyVibrance(blue, 80)

	skinBoost := RGBToHSL(LinearToSRGB(Clamp01(skinOut))).S - RGBToHSL(LinearToSRGB(skin)).S
	blueBoost := RGBToHSL(LinearToSRGB(Clamp01(blueOut))).S - RGBToHSL(LinearToSRGB(blue)).S

	if blueBoost <= skinBoost*1.3 {
		t.Errorf("Vibrance should boost blue (%.4f) noticeably more than skin tones (%.4f)", blueBoost, skinBoost)
	}

	// Out-of-gamut negative channel (e.g. from PrimaryMatrix) must not invert Vibrance.
	outOfGamut := RGB{R: 0.8, G: -0.1, B: 0.1}
	gotOOG := ApplyVibrance(outOfGamut, 50)
	if gotOOG.R < outOfGamut.R {
		t.Errorf("positive Vibrance with negative channel should not desaturate: got %+v", gotOOG)
	}
}
