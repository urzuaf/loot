package color

import (
	"testing"

	"loot/internal/preset"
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

func TestApplyColorGradingMidtonesAndGlobal(t *testing.T) {
	// Warm midtones should tint mid-gray strongly while leaving black/white anchored.
	cgMid := preset.ColorGrading{
		Midtones: preset.ColorWheel{Hue: 30, Saturation: 60},
		Blending: 50,
	}
	mid := RGB{R: 0.5, G: 0.5, B: 0.5}
	gotMid := ApplyColorGradingMidtonesAndGlobal(mid, cgMid)
	if gotMid.R <= gotMid.B {
		t.Errorf("warm midtones should boost R over B, got %+v", gotMid)
	}
	if got := ApplyColorGradingMidtonesAndGlobal(RGB{0, 0, 0}, cgMid); !almostEqualRGB(got, RGB{0, 0, 0}, 1e-6) {
		t.Errorf("midtones should leave black anchored, got %+v", got)
	}

	// Cool global wheel should tint both shadows and highlights toward blue.
	cgGlobal := preset.ColorGrading{
		Global: preset.ColorWheel{Hue: 220, Saturation: 50},
	}
	gotDark := ApplyColorGradingMidtonesAndGlobal(RGB{0.2, 0.2, 0.2}, cgGlobal)
	gotBright := ApplyColorGradingMidtonesAndGlobal(RGB{0.8, 0.8, 0.8}, cgGlobal)
	if gotDark.B <= gotDark.R || gotBright.B <= gotBright.R {
		t.Errorf("cool global tint should shift both dark (%+v) and bright (%+v) toward blue", gotDark, gotBright)
	}
}

func TestApplyColorGradingLuminance(t *testing.T) {
	dark := RGB{R: 0.2, G: 0.2, B: 0.2}
	bright := RGB{R: 0.8, G: 0.8, B: 0.8}

	// Positive shadow luminance lifts shadows without touching bright highlights.
	cgShadow := preset.ColorGrading{Shadows: preset.ColorWheel{Luminance: 60}}
	if got := ApplyColorGradingLuminance(dark, cgShadow); got.R <= dark.R {
		t.Errorf("positive shadow lum should lift darks, got %+v", got)
	}
	if got := ApplyColorGradingLuminance(bright, cgShadow); !almostEqualRGB(got, bright, 1e-5) {
		t.Errorf("shadow lum should leave brights untouched, got %+v", got)
	}

	// Negative highlight luminance pulls down brights.
	cgHigh := preset.ColorGrading{Highlights: preset.ColorWheel{Luminance: -60}}
	if got := ApplyColorGradingLuminance(bright, cgHigh); got.R >= bright.R {
		t.Errorf("negative highlight lum should darken brights, got %+v", got)
	}
}

func TestApplySplitToning_BlendingControlsOverlap(t *testing.T) {
	// Near the pivot (0.42), higher Blending should give stronger shadow tint reach
	// than Blending=0 (tight separation).
	nearPivot := RGB{R: 0.42, G: 0.42, B: 0.42}
	tight := ApplySplitToning(nearPivot, preset.ColorGrading{
		Shadows:  preset.ColorWheel{Hue: 40, Saturation: 80},
		Blending: 0,
	})
	wide := ApplySplitToning(nearPivot, preset.ColorGrading{
		Shadows:  preset.ColorWheel{Hue: 40, Saturation: 80},
		Blending: 100,
	})
	if (wide.R - wide.B) <= (tight.R - tight.B) {
		t.Errorf("Blending=100 should extend shadow tint further into midtones than Blending=0: wide=%+v tight=%+v", wide, tight)
	}
}
