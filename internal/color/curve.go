package color

import (
	"math"
	"sort"

	"hpa/internal/preset"
)

// ToneCurve evaluates a monotonic cubic Hermite spline (Fritsch-Carlson)
// over control points normalized to [0, 1].
type ToneCurve struct {
	xs []float64
	ys []float64
	ms []float64
}

// NewToneCurve builds a monotonic spline from the given control points.
// Returns nil if fewer than 2 distinct X points are provided (identity).
func NewToneCurve(points []preset.CurvePoint) *ToneCurve {
	if len(points) < 2 {
		return nil
	}

	sorted := make([]preset.CurvePoint, len(points))
	copy(sorted, points)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].X < sorted[j].X
	})

	// Deduplicate identical X coordinates, keeping the latest Y.
	xs := make([]float64, 0, len(sorted))
	ys := make([]float64, 0, len(sorted))
	for _, pt := range sorted {
		x := float64(clamp01(pt.X))
		y := float64(clamp01(pt.Y))
		if len(xs) > 0 && math.Abs(x-xs[len(xs)-1]) < 1e-6 {
			ys[len(ys)-1] = y
			continue
		}
		xs = append(xs, x)
		ys = append(ys, y)
	}

	n := len(xs)
	if n < 2 {
		return nil
	}

	// Secant slopes between consecutive control points.
	d := make([]float64, n-1)
	for i := 0; i < n-1; i++ {
		d[i] = (ys[i+1] - ys[i]) / (xs[i+1] - xs[i])
	}

	// Initial tangents.
	m := make([]float64, n)
	m[0] = d[0]
	m[n-1] = d[n-2]
	for i := 1; i < n-1; i++ {
		if d[i-1]*d[i] <= 0 {
			m[i] = 0
		} else {
			m[i] = 0.5 * (d[i-1] + d[i])
		}
	}

	// Fritsch-Carlson monotonicity constraint to prevent overshoot.
	for i := 0; i < n-1; i++ {
		if math.Abs(d[i]) < 1e-9 {
			m[i] = 0
			m[i+1] = 0
			continue
		}
		alpha := m[i] / d[i]
		beta := m[i+1] / d[i]
		h := math.Hypot(alpha, beta)
		if h > 3.0 {
			scale := 3.0 / h
			m[i] = scale * alpha * d[i]
			m[i+1] = scale * beta * d[i]
		}
	}

	return &ToneCurve{xs: xs, ys: ys, ms: m}
}

// Eval evaluates the tone curve at x in [0, 1].
func (tc *ToneCurve) Eval(x float32) float32 {
	if tc == nil {
		return x
	}

	xv := float64(clamp01(x))
	n := len(tc.xs)
	if xv <= tc.xs[0] {
		return float32(tc.ys[0])
	}
	if xv >= tc.xs[n-1] {
		return float32(tc.ys[n-1])
	}

	// Find segment i such that xs[i] <= xv <= xs[i+1].
	i := sort.SearchFloat64s(tc.xs, xv) - 1
	if i < 0 {
		i = 0
	}
	if i >= n-1 {
		i = n - 2
	}

	h := tc.xs[i+1] - tc.xs[i]
	t := (xv - tc.xs[i]) / h
	t2 := t * t
	t3 := t2 * t

	h00 := 2*t3 - 3*t2 + 1
	h10 := t3 - 2*t2 + t
	h01 := -2*t3 + 3*t2
	h11 := t3 - t2

	y := h00*tc.ys[i] + h10*h*tc.ms[i] + h01*tc.ys[i+1] + h11*h*tc.ms[i+1]
	return clamp01(float32(y))
}

// Apply evaluates the tone curve on each RGB channel (in sRGB space).
func (tc *ToneCurve) Apply(c RGB) RGB {
	if tc == nil {
		return c
	}
	return RGB{
		R: tc.Eval(c.R),
		G: tc.Eval(c.G),
		B: tc.Eval(c.B),
	}
}

// ApplyChannelCurves evaluates independent red, green, and blue tone curves
// on their respective channels (in sRGB space). Any nil curve is a no-op.
func ApplyChannelCurves(c RGB, red, green, blue *ToneCurve) RGB {
	return RGB{
		R: red.Eval(c.R),
		G: green.Eval(c.G),
		B: blue.Eval(c.B),
	}
}
