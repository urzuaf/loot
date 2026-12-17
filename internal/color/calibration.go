package color

import (
	"math"

	"loot/internal/preset"
)

// ApplyShadowTint shifts the green <-> magenta tint specifically in the shadows
// of a linear RGB color (-100 = green, +100 = magenta), leaving highlights intact.
func ApplyShadowTint(c RGB, shadowTint float32) RGB {
	if shadowTint == 0 {
		return c
	}

	y := float64(Luminance(c))
	if y <= 0 {
		return c
	}

	// Smooth shadow mask: strong near darks, zero near whites.
	p := math.Pow(math.Min(y, 1.0), 1.0/2.2)
	wShadow := (1.0 - p) * (1.0 - p)
	if wShadow < 1e-5 {
		return c
	}

	const tintStrength = 0.35
	ti := (float64(shadowTint) / 100.0) * wShadow

	rGain := math.Pow(2, 0.5*tintStrength*ti)
	gGain := math.Pow(2, -tintStrength*ti)
	bGain := math.Pow(2, 0.5*tintStrength*ti)

	lumGain := lumaR*rGain + lumaG*gGain + lumaB*bGain
	rGain /= lumGain
	gGain /= lumGain
	bGain /= lumGain

	return RGB{
		R: c.R * float32(rGain),
		G: c.G * float32(gGain),
		B: c.B * float32(bGain),
	}
}

// PrimaryMatrix is a row-normalized 3x3 linear RGB calibration matrix
// that shifts primary hues/saturations while preserving neutral grays.
type PrimaryMatrix struct {
	m [3][3]float32
}

// NewPrimaryMatrix builds a linear RGB 3x3 matrix from Camera Calibration
// Red/Green/Blue Hue and Saturation sliders (-100 to +100).
// Returns nil when all 6 primary sliders are zero (identity).
func NewPrimaryMatrix(cal preset.Calibration) *PrimaryMatrix {
	if cal.PrimariesZero() {
		return nil
	}

	hues := [3]float64{float64(cal.RedHue), float64(cal.GreenHue), float64(cal.BlueHue)}
	sats := [3]float64{float64(cal.RedSaturation), float64(cal.GreenSaturation), float64(cal.BlueSaturation)}

	var cols [3][3]float64
	for i := 0; i < 3; i++ {
		h := (hues[i] / 100.0) * 0.35
		if h >= 0 {
			cols[i][i] = 1.0 - h
			cols[i][(i+1)%3] = h
		} else {
			cols[i][i] = 1.0 + h
			cols[i][(i+2)%3] = -h
		}

		// Scale chroma around neutral (1/3, 1/3, 1/3) while keeping column sum = 1.
		satFactor := 1.0 + 0.5*(sats[i]/100.0)
		for k := 0; k < 3; k++ {
			cols[i][k] = 1.0/3.0 + (cols[i][k]-1.0/3.0)*satFactor
		}
	}

	// Assemble row-major matrix and normalize each row so neutral gray (x, x, x) stays (x, x, x).
	var mat PrimaryMatrix
	for r := 0; r < 3; r++ {
		rowSum := cols[0][r] + cols[1][r] + cols[2][r]
		if math.Abs(rowSum) < 1e-6 {
			rowSum = 1.0
		}
		for c := 0; c < 3; c++ {
			mat.m[r][c] = float32(cols[c][r] / rowSum)
		}
	}
	return &mat
}

// Apply transforms a linear RGB color using the calibration matrix.
func (pm *PrimaryMatrix) Apply(c RGB) RGB {
	if pm == nil {
		return c
	}
	return RGB{
		R: pm.m[0][0]*c.R + pm.m[0][1]*c.G + pm.m[0][2]*c.B,
		G: pm.m[1][0]*c.R + pm.m[1][1]*c.G + pm.m[1][2]*c.B,
		B: pm.m[2][0]*c.R + pm.m[2][1]*c.G + pm.m[2][2]*c.B,
	}
}
