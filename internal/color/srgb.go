package color

import "math"

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// Clamp01 clamps each RGB channel to the [0, 1] range.
func Clamp01(c RGB) RGB {
	return RGB{
		R: clamp01(c.R),
		G: clamp01(c.G),
		B: clamp01(c.B),
	}
}

// SRGBToLinearChannel converts a single sRGB channel [0, 1] to linear light
// using the IEC 61966-2-1 transfer function.
func SRGBToLinearChannel(v float32) float32 {
	if v <= 0 {
		return 0
	}
	if v <= 0.04045 {
		return v / 12.92
	}
	return float32(math.Pow((float64(v)+0.055)/1.055, 2.4))
}

// LinearToSRGBChannel converts a single linear light channel [0, 1] to sRGB
// using the IEC 61966-2-1 transfer function.
func LinearToSRGBChannel(v float32) float32 {
	if v <= 0 {
		return 0
	}
	if v <= 0.0031308 {
		return v * 12.92
	}
	return float32(1.055*math.Pow(float64(v), 1.0/2.4) - 0.055)
}

// SRGBToLinear converts an RGB color from sRGB space to linear RGB space.
func SRGBToLinear(c RGB) RGB {
	return RGB{
		R: SRGBToLinearChannel(c.R),
		G: SRGBToLinearChannel(c.G),
		B: SRGBToLinearChannel(c.B),
	}
}

// LinearToSRGB converts an RGB color from linear RGB space to sRGB space.
func LinearToSRGB(c RGB) RGB {
	return RGB{
		R: LinearToSRGBChannel(c.R),
		G: LinearToSRGBChannel(c.G),
		B: LinearToSRGBChannel(c.B),
	}
}
