package preset

// Preset is the format-agnostic representation of a photographic preset.
// Zero values represent neutral (no-op) adjustments.
type Preset struct {
	Name         string
	WhiteBalance WhiteBalance
	Tone         Tone
	Color        Color
	HSL          HSL
	ColorGrading ColorGrading
	Calibration  Calibration
}

// WhiteBalance holds relative (-100 to +100) and optional absolute (Kelvin/Tint)
// white balance adjustments.
type WhiteBalance struct {
	Mode         string
	Temperature  float32
	Tint         float32
	Kelvin       float32 // Absolute color temperature in Kelvin (0 = unset, 5500 = neutral daylight)
	AbsoluteTint float32 // Absolute tint (-150 to +150)
}

// CurvePoint represents a control point on a tone curve normalized to [0, 1].
type CurvePoint struct {
	X float32
	Y float32
}

// ParametricCurve holds the 4-zone parametric tone curve sliders (-100 to +100)
// and their optional split points (0 to 100, defaulting to 25 / 50 / 75).
type ParametricCurve struct {
	Shadows        float32
	Darks          float32
	Lights         float32
	Highlights     float32
	ShadowSplit    float32
	MidtoneSplit   float32
	HighlightSplit float32
}

// IsZero reports whether all 4 parametric curve adjustment sliders are zero.
func (p ParametricCurve) IsZero() bool {
	return p.Shadows == 0 && p.Darks == 0 && p.Lights == 0 && p.Highlights == 0
}

// Tone holds tonal adjustments.
type Tone struct {
	// Exposure is measured in stops (EV), typically -5.0 to +5.0.
	Exposure float32
	// Contrast, Highlights, Shadows, Whites, and Blacks are relative (-100 to +100).
	Contrast   float32
	Highlights float32
	Shadows    float32
	Whites     float32
	Blacks     float32
	// Parametric holds the 4-zone parametric tone curve adjustments.
	Parametric ParametricCurve
	// Curve holds optional master tone curve control points in [0, 1].
	Curve []CurvePoint
	// Per-channel RGB tone curve control points in [0, 1].
	CurveRed   []CurvePoint
	CurveGreen []CurvePoint
	CurveBlue  []CurvePoint
}

// PointColor represents a single Lightroom Point Color swatch targeting a specific
// (SrcHue, SrcSat, SrcLum) color with smooth falloff.
type PointColor struct {
	SrcHue      float32 // 0 to 360 degrees
	SrcSat      float32 // 0 to 1
	SrcLum      float32 // 0 to 1
	HueShift    float32 // -1 to +1
	SatShift    float32 // -1 to +1
	LumShift    float32 // -1 to +1
	RangeAmount float32 // 0 to 1
}

// Color holds global color adjustments.
type Color struct {
	// Vibrance and Saturation are relative adjustments, typically -100 to +100.
	Vibrance   float32
	Saturation float32
	// PointColors holds active Lightroom Point Color swatches.
	PointColors []PointColor
	// Grayscale enables Black & White mode using GrayMixer channel weights.
	Grayscale bool
	GrayMixer HSLChannels
}

// HSLChannels holds per-color adjustments for the 8 Lightroom color bands (-100 to +100).
type HSLChannels struct {
	Red     float32
	Orange  float32
	Yellow  float32
	Green   float32
	Aqua    float32
	Blue    float32
	Purple  float32
	Magenta float32
}

// IsZero reports whether all 8 color channel adjustments are zero.
func (c HSLChannels) IsZero() bool {
	return c == (HSLChannels{})
}

// HSL holds per-color Hue, Saturation, and Luminance adjustments.
type HSL struct {
	Hue        HSLChannels
	Saturation HSLChannels
	Luminance  HSLChannels
}

// ColorWheel represents a single Color Grading / Split Toning wheel.
type ColorWheel struct {
	Hue        float32 // 0 to 360 degrees
	Saturation float32 // 0 to 100
	Luminance  float32 // -100 to +100
}

// ColorGrading holds Split Toning and Color Grading adjustments.
type ColorGrading struct {
	Shadows    ColorWheel
	Midtones   ColorWheel
	Highlights ColorWheel
	Global     ColorWheel
	Balance    float32 // -100 to +100
	Blending   float32 // 0 to 100
}

// Calibration holds Camera Calibration adjustments (-100 to +100).
type Calibration struct {
	ShadowTint      float32
	RedHue          float32
	RedSaturation   float32
	GreenHue        float32
	GreenSaturation float32
	BlueHue         float32
	BlueSaturation  float32
}

// PrimariesZero reports whether all 6 primary Hue/Saturation sliders are zero.
func (c Calibration) PrimariesZero() bool {
	return c.RedHue == 0 && c.RedSaturation == 0 &&
		c.GreenHue == 0 && c.GreenSaturation == 0 &&
		c.BlueHue == 0 && c.BlueSaturation == 0
}
