package color

import (
	"math"

	"loot/internal/preset"
)

func hueDistanceDeg(a, b float64) float64 {
	d := math.Abs(wrapHue(a) - wrapHue(b))
	if d > 180.0 {
		d = 360.0 - d
	}
	return d
}

// ApplyPointColors applies Lightroom Point Color targeted HSL shifts in sRGB space.
func ApplyPointColors(c RGB, points []preset.PointColor) RGB {
	if len(points) == 0 {
		return c
	}

	hsl := RGBToHSL(c)
	h := float64(hsl.H)
	s := float64(hsl.S)
	l := float64(hsl.L)

	for _, pt := range points {
		rangeScale := 0.25 + 0.75*float64(clamp01(pt.RangeAmount))
		dh := hueDistanceDeg(h, float64(pt.SrcHue)) / (35.0 * rangeScale)
		ds := (s - float64(pt.SrcSat)) / (0.45 * rangeScale)
		dl := (l - float64(pt.SrcLum)) / (0.50 * rangeScale)

		w := math.Exp(-(dh*dh + ds*ds + dl*dl))
		if w < 1e-4 {
			continue
		}

		h = wrapHue(h + float64(pt.HueShift)*60.0*w)

		satFactor := 1.0 + float64(pt.SatShift)*w
		if satFactor < 0 {
			satFactor = 0
		}
		s = math.Min(1.0, math.Max(0.0, s*satFactor))

		lumDelta := float64(pt.LumShift) * 0.40 * w
		if lumDelta > 0 {
			l = l + (1.0-l)*lumDelta
		} else {
			l = l * (1.0 + lumDelta)
		}
		l = math.Min(1.0, math.Max(0.0, l))
	}

	return HSLToRGB(HSL{
		H: float32(h),
		S: float32(s),
		L: float32(l),
	})
}
