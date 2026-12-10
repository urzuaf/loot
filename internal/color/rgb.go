package color

type RGB struct {
	R, G, B float32
}

// Inverse returns the negative of the input color.
func Inverse(c RGB) RGB {
	return RGB{
		R: 1 - c.R,
		G: 1 - c.G,
		B: 1 - c.B,
	}
}
