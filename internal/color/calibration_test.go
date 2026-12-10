package color

import "testing"

func TestApplyShadowTint(t *testing.T) {
	shadow := RGB{R: 0.04, G: 0.04, B: 0.04}
	highlight := RGB{R: 0.95, G: 0.95, B: 0.95}

	// Positive ShadowTint shifts shadows toward magenta (lower G relative to R & B).
	magenta := ApplyShadowTint(shadow, 80)
	if magenta.G >= magenta.R || magenta.G >= magenta.B {
		t.Errorf("positive ShadowTint should shift shadows toward magenta, got %+v", magenta)
	}

	// Negative ShadowTint shifts shadows toward green (higher G relative to R & B).
	green := ApplyShadowTint(shadow, -80)
	if green.G <= green.R || green.G <= green.B {
		t.Errorf("negative ShadowTint should shift shadows toward green, got %+v", green)
	}

	// Highlights should be nearly unaffected.
	gotHigh := ApplyShadowTint(highlight, 80)
	if !almostEqualRGB(gotHigh, highlight, 1e-3) {
		t.Errorf("ShadowTint should barely affect highlights: got %+v, want ~%+v", gotHigh, highlight)
	}

	// Zero is exact identity.
	if got := ApplyShadowTint(shadow, 0); !almostEqualRGB(got, shadow, 1e-6) {
		t.Errorf("ShadowTint 0 = %+v, want identity", got)
	}
}
