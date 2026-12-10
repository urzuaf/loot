package color

import (
	"testing"

	"hpa/internal/preset"
)

func TestApplySplitToning(t *testing.T) {
	cg := preset.ColorGrading{
		Shadows:    preset.ColorWheel{Hue: 40, Saturation: 60},  // warm gold
		Highlights: preset.ColorWheel{Hue: 220, Saturation: 60}, // cool blue
		Balance:    0,
	}

	// Dark gray should pick up warm shadows (R > B).
	shadow := RGB{R: 0.2, G: 0.2, B: 0.2}
	gotShadow := ApplySplitToning(shadow, cg)
	if gotShadow.R <= gotShadow.B {
		t.Errorf("warm shadow toning should boost R over B, got %+v", gotShadow)
	}

	// Bright gray should pick up cool highlights (B > R).
	highlight := RGB{R: 0.8, G: 0.8, B: 0.8}
	gotHighlight := ApplySplitToning(highlight, cg)
	if gotHighlight.B <= gotHighlight.R {
		t.Errorf("cool highlight toning should boost B over R, got %+v", gotHighlight)
	}

	// Pure black and white should remain anchored.
	if got := ApplySplitToning(RGB{0, 0, 0}, cg); !almostEqualRGB(got, RGB{0, 0, 0}, 1e-6) {
		t.Errorf("black should stay black, got %+v", got)
	}
	if got := ApplySplitToning(RGB{1, 1, 1}, cg); !almostEqualRGB(got, RGB{1, 1, 1}, 1e-6) {
		t.Errorf("white should stay white, got %+v", got)
	}

	// Zero saturation should be exact identity.
	mid := RGB{R: 0.4, G: 0.5, B: 0.6}
	if got := ApplySplitToning(mid, preset.ColorGrading{}); !almostEqualRGB(got, mid, 1e-6) {
		t.Errorf("zero split toning = %+v, want identity %+v", got, mid)
	}
}
