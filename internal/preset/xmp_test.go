package preset

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func almostEqual(a, b float32) bool {
	return math.Abs(float64(a-b)) < 1e-5
}

func TestParseXMP_AllSupportedFields(t *testing.T) {
	const sample = `
<x:xmpmeta xmlns:x="adobe:ns:meta/">
 <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <rdf:Description rdf:about=""
    xmlns:crs="http://ns.adobe.com/camera-raw-settings/1.0/"
    crs:WhiteBalance="Custom"
    crs:Temperature="6500"
    crs:Tint="+12"
    crs:IncrementalTemperature="+15"
    crs:IncrementalTint="-7"
    crs:Exposure2012="+1.25"
    crs:Contrast2012="+17"
    crs:Highlights2012="-60"
    crs:Shadows2012="+80"
    crs:Whites2012="+26"
    crs:Blacks2012="-45"
    crs:ParametricShadows="+12"
    crs:ParametricDarks="-8"
    crs:ParametricLights="+6"
    crs:ParametricHighlights="-15"
    crs:ParametricShadowSplit="25"
    crs:ParametricMidtoneSplit="50"
    crs:ParametricHighlightSplit="75"
    crs:Vibrance="+48"
    crs:Saturation="-20"
    crs:HueAdjustmentRed="-9"
    crs:HueAdjustmentOrange="-12"
    crs:HueAdjustmentYellow="-18"
    crs:HueAdjustmentGreen="+5"
    crs:HueAdjustmentAqua="-7"
    crs:HueAdjustmentBlue="-5"
    crs:HueAdjustmentPurple="-33"
    crs:HueAdjustmentMagenta="-20"
    crs:SaturationAdjustmentRed="+10"
    crs:SaturationAdjustmentOrange="-15"
    crs:SaturationAdjustmentYellow="-25"
    crs:SaturationAdjustmentGreen="-40"
    crs:SaturationAdjustmentAqua="+5"
    crs:SaturationAdjustmentBlue="+20"
    crs:SaturationAdjustmentPurple="-10"
    crs:SaturationAdjustmentMagenta="+30"
    crs:LuminanceAdjustmentRed="+5"
    crs:LuminanceAdjustmentOrange="+12"
    crs:LuminanceAdjustmentYellow="-8"
    crs:LuminanceAdjustmentGreen="-15"
    crs:LuminanceAdjustmentAqua="-3"
    crs:LuminanceAdjustmentBlue="-14"
    crs:LuminanceAdjustmentPurple="+6"
    crs:LuminanceAdjustmentMagenta="-2"
    crs:SplitToningShadowHue="44"
    crs:SplitToningShadowSaturation="26"
    crs:SplitToningHighlightHue="8"
    crs:SplitToningHighlightSaturation="20"
    crs:SplitToningBalance="-15"
    crs:ColorGradeMidtoneHue="120"
    crs:ColorGradeMidtoneSat="15"
    crs:ColorGradeGlobalHue="200"
    crs:ColorGradeGlobalSat="10"
    crs:ColorGradeShadowLum="-12"
    crs:ColorGradeMidtoneLum="+8"
    crs:ColorGradeHighlightLum="-5"
    crs:ColorGradeGlobalLum="+3"
    crs:ColorGradeBlending="80"
    crs:ShadowTint="-14"
    crs:RedHue="+3"
    crs:RedSaturation="-10"
    crs:GreenHue="+5"
    crs:GreenSaturation="+8"
    crs:BlueHue="-12"
    crs:BlueSaturation="+15"
    crs:ConvertToGrayscale="True"
    crs:GrayMixerRed="+25"
    crs:GrayMixerBlue="-40">
   <crs:Name>
    <rdf:Alt>
     <rdf:li xml:lang="x-default">Warm Sunset</rdf:li>
    </rdf:Alt>
   </crs:Name>
   <crs:ToneCurvePV2012>
    <rdf:Seq>
     <rdf:li>0, 9</rdf:li>
     <rdf:li>255, 238</rdf:li>
    </rdf:Seq>
   </crs:ToneCurvePV2012>
   <crs:ToneCurvePV2012Red>
    <rdf:Seq>
     <rdf:li>0, 10</rdf:li>
     <rdf:li>255, 255</rdf:li>
    </rdf:Seq>
   </crs:ToneCurvePV2012Red>
   <crs:ToneCurvePV2012Green>
    <rdf:Seq>
     <rdf:li>0, 0</rdf:li>
     <rdf:li>128, 140</rdf:li>
     <rdf:li>255, 255</rdf:li>
    </rdf:Seq>
   </crs:ToneCurvePV2012Green>
   <crs:ToneCurvePV2012Blue>
    <rdf:Seq>
     <rdf:li>0, 20</rdf:li>
     <rdf:li>255, 230</rdf:li>
    </rdf:Seq>
   </crs:ToneCurvePV2012Blue>
   <crs:PointColors>
    <rdf:Seq>
     <rdf:li>-1.000000, -1.000000, -1.000000, -1.000000, -1.000000, -1.000000, -1.000000</rdf:li>
     <rdf:li>120.0, 0.8, 0.5, 0.25, -0.3, 0.1, 0.5</rdf:li>
    </rdf:Seq>
   </crs:PointColors>
  </rdf:Description>
 </rdf:RDF>
</x:xmpmeta>`

	p, err := ParseXMP(strings.NewReader(sample))
	if err != nil {
		t.Fatalf("ParseXMP returned unexpected error: %v", err)
	}

	if p.Name != "Warm Sunset" {
		t.Errorf("Name = %q, want %q", p.Name, "Warm Sunset")
	}
	if !almostEqual(p.WhiteBalance.Temperature, 15) {
		t.Errorf("Temperature = %v, want 15", p.WhiteBalance.Temperature)
	}
	if !almostEqual(p.WhiteBalance.Tint, -7) {
		t.Errorf("Tint = %v, want -7", p.WhiteBalance.Tint)
	}
	if p.WhiteBalance.Mode != "Custom" || !almostEqual(p.WhiteBalance.Kelvin, 6500) || !almostEqual(p.WhiteBalance.AbsoluteTint, 12) {
		t.Errorf("unexpected absolute WhiteBalance: %+v", p.WhiteBalance)
	}
	if !almostEqual(p.Tone.Exposure, 1.25) {
		t.Errorf("Exposure = %v, want 1.25", p.Tone.Exposure)
	}
	if !almostEqual(p.Tone.Contrast, 17) || !almostEqual(p.Tone.Highlights, -60) ||
		!almostEqual(p.Tone.Shadows, 80) || !almostEqual(p.Tone.Whites, 26) ||
		!almostEqual(p.Tone.Blacks, -45) {
		t.Errorf("unexpected Tone fields: %+v", p.Tone)
	}
	if !almostEqual(p.Tone.Parametric.Shadows, 12) || !almostEqual(p.Tone.Parametric.Darks, -8) ||
		!almostEqual(p.Tone.Parametric.Lights, 6) || !almostEqual(p.Tone.Parametric.Highlights, -15) ||
		!almostEqual(p.Tone.Parametric.MidtoneSplit, 50) {
		t.Errorf("unexpected Tone.Parametric: %+v", p.Tone.Parametric)
	}
	if len(p.Tone.Curve) != 2 || !almostEqual(p.Tone.Curve[0].Y, 9.0/255.0) || !almostEqual(p.Tone.Curve[1].Y, 238.0/255.0) {
		t.Errorf("unexpected Tone.Curve: %+v", p.Tone.Curve)
	}
	if len(p.Tone.CurveRed) != 2 || !almostEqual(p.Tone.CurveRed[0].Y, 10.0/255.0) {
		t.Errorf("unexpected Tone.CurveRed: %+v", p.Tone.CurveRed)
	}
	if len(p.Tone.CurveGreen) != 3 || !almostEqual(p.Tone.CurveGreen[1].Y, 140.0/255.0) {
		t.Errorf("unexpected Tone.CurveGreen: %+v", p.Tone.CurveGreen)
	}
	if len(p.Tone.CurveBlue) != 2 || !almostEqual(p.Tone.CurveBlue[0].Y, 20.0/255.0) || !almostEqual(p.Tone.CurveBlue[1].Y, 230.0/255.0) {
		t.Errorf("unexpected Tone.CurveBlue: %+v", p.Tone.CurveBlue)
	}
	if !almostEqual(p.Color.Vibrance, 48) {
		t.Errorf("Vibrance = %v, want 48", p.Color.Vibrance)
	}
	if !almostEqual(p.Color.Saturation, -20) {
		t.Errorf("Saturation = %v, want -20", p.Color.Saturation)
	}
	if !p.Color.Grayscale || !almostEqual(p.Color.GrayMixer.Red, 25) || !almostEqual(p.Color.GrayMixer.Blue, -40) {
		t.Errorf("unexpected Grayscale/GrayMixer: %+v", p.Color)
	}
	if len(p.Color.PointColors) != 1 || !almostEqual(p.Color.PointColors[0].SrcHue, 120) ||
		!almostEqual(p.Color.PointColors[0].HueShift, 0.25) {
		t.Errorf("unexpected PointColors: %+v", p.Color.PointColors)
	}
	wantHue := HSLChannels{
		Red: -9, Orange: -12, Yellow: -18, Green: 5,
		Aqua: -7, Blue: -5, Purple: -33, Magenta: -20,
	}
	if p.HSL.Hue != wantHue {
		t.Errorf("HSL.Hue = %+v, want %+v", p.HSL.Hue, wantHue)
	}
	wantSat := HSLChannels{
		Red: 10, Orange: -15, Yellow: -25, Green: -40,
		Aqua: 5, Blue: 20, Purple: -10, Magenta: 30,
	}
	if p.HSL.Saturation != wantSat {
		t.Errorf("HSL.Saturation = %+v, want %+v", p.HSL.Saturation, wantSat)
	}
	wantLum := HSLChannels{
		Red: 5, Orange: 12, Yellow: -8, Green: -15,
		Aqua: -3, Blue: -14, Purple: 6, Magenta: -2,
	}
	if p.HSL.Luminance != wantLum {
		t.Errorf("HSL.Luminance = %+v, want %+v", p.HSL.Luminance, wantLum)
	}
	if !almostEqual(p.ColorGrading.Shadows.Hue, 44) || !almostEqual(p.ColorGrading.Shadows.Saturation, 26) ||
		!almostEqual(p.ColorGrading.Highlights.Hue, 8) || !almostEqual(p.ColorGrading.Highlights.Saturation, 20) ||
		!almostEqual(p.ColorGrading.Balance, -15) ||
		!almostEqual(p.ColorGrading.Midtones.Hue, 120) || !almostEqual(p.ColorGrading.Midtones.Saturation, 15) ||
		!almostEqual(p.ColorGrading.Global.Hue, 200) || !almostEqual(p.ColorGrading.Global.Saturation, 10) ||
		!almostEqual(p.ColorGrading.Shadows.Luminance, -12) || !almostEqual(p.ColorGrading.Midtones.Luminance, 8) ||
		!almostEqual(p.ColorGrading.Highlights.Luminance, -5) || !almostEqual(p.ColorGrading.Global.Luminance, 3) ||
		!almostEqual(p.ColorGrading.Blending, 80) {
		t.Errorf("unexpected ColorGrading: %+v", p.ColorGrading)
	}
	if !almostEqual(p.Calibration.ShadowTint, -14) ||
		!almostEqual(p.Calibration.RedHue, 3) || !almostEqual(p.Calibration.RedSaturation, -10) ||
		!almostEqual(p.Calibration.GreenHue, 5) || !almostEqual(p.Calibration.GreenSaturation, 8) ||
		!almostEqual(p.Calibration.BlueHue, -12) || !almostEqual(p.Calibration.BlueSaturation, 15) {
		t.Errorf("unexpected Calibration: %+v", p.Calibration)
	}
}

func TestParseXMP_MissingAndEmptyAttributesDefaultToZero(t *testing.T) {
	const sample = `
<x:xmpmeta xmlns:x="adobe:ns:meta/">
 <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <rdf:Description rdf:about=""
    xmlns:crs="http://ns.adobe.com/camera-raw-settings/1.0/"
    crs:Exposure2012="">
  </rdf:Description>
 </rdf:RDF>
</x:xmpmeta>`

	p, err := ParseXMP(strings.NewReader(sample))
	if err != nil {
		t.Fatalf("ParseXMP returned unexpected error: %v", err)
	}

	if p.Name != "" || p.Tone.Exposure != 0 || p.Color.Saturation != 0 ||
		p.WhiteBalance.Temperature != 0 || p.WhiteBalance.Tint != 0 {
		t.Errorf("expected neutral zero preset, got %+v", p)
	}
}

func TestParseXMP_Errors(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name:  "invalid XML",
			input: "<x:xmpmeta><broken>",
		},
		{
			name: "missing rdf:Description",
			input: `<x:xmpmeta xmlns:x="adobe:ns:meta/">
				<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"></rdf:RDF>
			</x:xmpmeta>`,
		},
		{
			name: "invalid float attribute",
			input: `<x:xmpmeta xmlns:x="adobe:ns:meta/">
				<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
					<rdf:Description xmlns:crs="http://ns.adobe.com/camera-raw-settings/1.0/" crs:Exposure2012="abc"/>
				</rdf:RDF>
			</x:xmpmeta>`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseXMP(strings.NewReader(tc.input)); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestLoadXMP_RealPresetFile(t *testing.T) {
	path := filepath.Join("..", "..", "TestData", "xmp", "emerald-spire-warmth-mobile-and-desktop-lightroom-presets.xmp")
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		t.Skipf("skipping local preset test: %s not present", path)
	}

	p, err := LoadXMP(path)
	if err != nil {
		t.Fatalf("LoadXMP returned unexpected error: %v", err)
	}

	const wantName = "PRESETOK.COM - emerald-spire-warmth"
	if p.Name != wantName {
		t.Errorf("Name = %q, want %q", p.Name, wantName)
	}
	if !almostEqual(p.WhiteBalance.Temperature, 0) {
		t.Errorf("Temperature = %v, want 0", p.WhiteBalance.Temperature)
	}
	if !almostEqual(p.WhiteBalance.Tint, 0) {
		t.Errorf("Tint = %v, want 0", p.WhiteBalance.Tint)
	}
	if !almostEqual(p.Tone.Exposure, 2.37) {
		t.Errorf("Exposure = %v, want 2.37", p.Tone.Exposure)
	}
	if !almostEqual(p.Tone.Contrast, 17) || !almostEqual(p.Tone.Highlights, -60) || !almostEqual(p.Tone.Shadows, 80) {
		t.Errorf("unexpected Tone values: %+v", p.Tone)
	}
	if len(p.Tone.Curve) != 4 {
		t.Errorf("len(Tone.Curve) = %d, want 4", len(p.Tone.Curve))
	}
	if !almostEqual(p.Color.Vibrance, 48) {
		t.Errorf("Vibrance = %v, want 48", p.Color.Vibrance)
	}
	if !almostEqual(p.Color.Saturation, 8) {
		t.Errorf("Saturation = %v, want 8", p.Color.Saturation)
	}
	if !almostEqual(p.HSL.Hue.Red, -9) || !almostEqual(p.HSL.Hue.Purple, -33) || !almostEqual(p.HSL.Hue.Magenta, -20) {
		t.Errorf("unexpected HSL.Hue values: %+v", p.HSL.Hue)
	}
	if !almostEqual(p.HSL.Luminance.Aqua, -3) || !almostEqual(p.HSL.Luminance.Blue, -14) {
		t.Errorf("unexpected HSL.Luminance values: %+v", p.HSL.Luminance)
	}
	if !almostEqual(p.ColorGrading.Shadows.Hue, 44) || !almostEqual(p.ColorGrading.Shadows.Saturation, 26) ||
		!almostEqual(p.ColorGrading.Highlights.Hue, 8) || !almostEqual(p.ColorGrading.Highlights.Saturation, 20) {
		t.Errorf("unexpected ColorGrading values: %+v", p.ColorGrading)
	}
	if !almostEqual(p.Calibration.RedHue, 3) || !almostEqual(p.Calibration.RedSaturation, -10) ||
		!almostEqual(p.Calibration.BlueHue, -3) {
		t.Errorf("unexpected Calibration values: %+v", p.Calibration)
	}
}
