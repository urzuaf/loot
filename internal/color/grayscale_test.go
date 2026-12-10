package color

import (
	"testing"

	"hpa/internal/preset"
)

func TestApplyGrayscale(t *testing.T) {
	red := RGB{R: 0.9, G: 0.1, B: 0.1}
	blue := RGB{R: 0.1, G: 0.2, B: 0.9}

	// Disabled is an exact no-op.
	if got := ApplyGrayscale(red, false, preset.HSLChannels{Red: 100}); !almostEqualRGB(got, red, 1e-6) {
		t.Errorf("disabled grayscale modified color: got %+v", got)
	}

	// Enabled produces neutral gray (R == G == B).
	bw := ApplyGrayscale(red, true, preset.HSLChannels{})
	if !almostEqual(bw.R, bw.G, 1e-6) || !almostEqual(bw.G, bw.B, 1e-6) {
		t.Errorf("grayscale output is not neutral: %+v", bw)
	}

	// Positive Red mixer brightens red; negative Blue mixer darkens blue.
	bwRedBright := ApplyGrayscale(red, true, preset.HSLChannels{Red: 60})
	if bwRedBright.R <= bw.R {
		t.Errorf("positive GrayMixerRed should brighten red in B&W: got %.4f vs %.4f", bwRedBright.R, bw.R)
	}

	bwBlueBase := ApplyGrayscale(blue, true, preset.HSLChannels{})
	bwBlueDark := ApplyGrayscale(blue, true, preset.HSLChannels{Blue: -60})
	if bwBlueDark.R >= bwBlueBase.R {
		t.Errorf("negative GrayMixerBlue should darken blue in B&W: got %.4f vs %.4f", bwBlueDark.R, bwBlueBase.R)
	}
}
