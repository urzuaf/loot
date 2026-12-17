package color

import (
	"testing"

	"loot/internal/preset"
)

func TestApplyPointColors(t *testing.T) {
	points := []preset.PointColor{
		{
			SrcHue:      120, // green
			SrcSat:      0.8,
			SrcLum:      0.5,
			HueShift:    0.5,  // rotate green toward aqua
			SatShift:    -0.5, // desaturate green
			LumShift:    0,
			RangeAmount: 0.5,
		},
	}

	// Matching green should shift hue and drop saturation.
	green := HSLToRGB(HSL{H: 120, S: 0.8, L: 0.5})
	gotGreen := ApplyPointColors(green, points)
	gotHSL := RGBToHSL(gotGreen)
	if gotHSL.H <= 125 || gotHSL.S >= 0.7 {
		t.Errorf("PointColor should shift matching green hue/sat: got HSL %+v", gotHSL)
	}

	// Distant red (H=0) should remain virtually untouched.
	red := HSLToRGB(HSL{H: 0, S: 0.8, L: 0.5})
	gotRed := ApplyPointColors(red, points)
	if !almostEqualRGB(gotRed, red, 1e-3) {
		t.Errorf("PointColor targeting green should not alter red: got %+v, want %+v", gotRed, red)
	}

	// Empty slice is exact identity.
	if got := ApplyPointColors(green, nil); !almostEqualRGB(got, green, 1e-6) {
		t.Errorf("empty PointColors should be identity, got %+v", got)
	}
}
