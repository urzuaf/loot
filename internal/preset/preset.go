package preset

// Preset is the format-agnostic representation of a photographic preset.
// Zero values represent neutral (no-op) adjustments.
type Preset struct {
	Name         string
	WhiteBalance WhiteBalance
	Tone         Tone
	Color        Color
}

// WhiteBalance holds relative white balance adjustments (typically -100 to +100).
type WhiteBalance struct {
	Temperature float32
	Tint        float32
}

// CurvePoint represents a control point on a tone curve normalized to [0, 1].
type CurvePoint struct {
	X float32
	Y float32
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
	// Curve holds optional master tone curve control points in [0, 1].
	Curve []CurvePoint
	// Per-channel RGB tone curve control points in [0, 1].
	CurveRed   []CurvePoint
	CurveGreen []CurvePoint
	CurveBlue  []CurvePoint
}

// Color holds global color adjustments.
type Color struct {
	// Vibrance and Saturation are relative adjustments, typically -100 to +100.
	Vibrance   float32
	Saturation float32
}
