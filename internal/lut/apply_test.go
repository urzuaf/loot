package lut

import (
	"image"
	stdcolor "image/color"
	"testing"

	"loot/internal/color"
)

func TestCubeSample_IdentityAndInverse(t *testing.T) {
	id := NewIdentity(9)
	inv := Generate(9, color.Inverse)

	samples := []color.RGB{
		{R: 0, G: 0, B: 0},
		{R: 1, G: 1, B: 1},
		{R: 0.5, G: 0.5, B: 0.5},
		{R: 0.13, G: 0.47, B: 0.89},
		{R: 0.99, G: 0.01, B: 0.33},
	}

	for _, s := range samples {
		if got := id.Sample(s); !almostEqualRGB(got, s, 1e-5) {
			t.Errorf("identity.Sample(%+v) = %+v, want %+v", s, got, s)
		}
		wantInv := color.Inverse(s)
		if got := inv.Sample(s); !almostEqualRGB(got, wantInv, 1e-5) {
			t.Errorf("inverse.Sample(%+v) = %+v, want %+v", s, got, wantInv)
		}
	}
}

func TestCubeSample_TrilinearMidpoints(t *testing.T) {
	// Linear transform is reproduced exactly by trilinear interpolation at any point.
	linear := Generate(3, func(c color.RGB) color.RGB {
		return color.RGB{
			R: 0.5 * c.R,
			G: 0.25*c.G + 0.1,
			B: 0.8*c.B + 0.05,
		}
	})

	probes := []color.RGB{
		{R: 0.25, G: 0.25, B: 0.25},
		{R: 0.37, G: 0.62, B: 0.81},
		{R: 0.75, G: 0.12, B: 0.44},
	}
	for _, p := range probes {
		want := color.RGB{
			R: 0.5 * p.R,
			G: 0.25*p.G + 0.1,
			B: 0.8*p.B + 0.05,
		}
		if got := linear.Sample(p); !almostEqualRGB(got, want, 1e-5) {
			t.Errorf("linear.Sample(%+v) = %+v, want %+v", p, got, want)
		}
	}
}

func TestCubeSample_OutOfBoundsAndNil(t *testing.T) {
	in := color.RGB{R: 0.3, G: 0.6, B: 0.9}

	var nilCube *Cube
	if got := nilCube.Sample(in); !almostEqualRGB(got, in, 1e-6) {
		t.Errorf("nil.Sample(%+v) = %+v, want unchanged", in, got)
	}

	empty := &Cube{}
	if got := empty.Sample(in); !almostEqualRGB(got, in, 1e-6) {
		t.Errorf("empty.Sample(%+v) = %+v, want unchanged", in, got)
	}

	id := NewIdentity(5)
	gotLow := id.Sample(color.RGB{R: -0.5, G: -1, B: 0.5})
	if !almostEqualRGB(gotLow, color.RGB{R: 0, G: 0, B: 0.5}, 1e-5) {
		t.Errorf("out-of-bounds low = %+v, want {0 0 0.5}", gotLow)
	}
	gotHigh := id.Sample(color.RGB{R: 1.5, G: 2.0, B: 0.2})
	if !almostEqualRGB(gotHigh, color.RGB{R: 1, G: 1, B: 0.2}, 1e-5) {
		t.Errorf("out-of-bounds high = %+v, want {1 1 0.2}", gotHigh)
	}
}

func TestApplyImage_IdentityInverseIntensityAndAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			src.SetNRGBA(x, y, stdcolor.NRGBA{
				R: uint8(x * 16),
				G: uint8(y * 16),
				B: 100,
				A: 200,
			})
		}
	}

	// Nil source returns nil.
	if got := ApplyImage(nil, NewIdentity(5), 1); got != nil {
		t.Fatalf("ApplyImage(nil) = %v, want nil", got)
	}

	// Identity preserves RGB and Alpha.
	outID := ApplyImage(src, NewIdentity(9), 1.0)
	px := outID.RGBAAt(4, 6)
	if px.R != 64 || px.G != 96 || px.B != 100 || px.A != 200 {
		t.Errorf("identity pixel (4,6) = %+v, want {64 96 100 200}", px)
	}

	// Inverse at intensity 1.0 inverts RGB while preserving Alpha.
	inv := Generate(9, color.Inverse)
	outInv := ApplyImage(src, inv, 1.0)
	pxInv := outInv.RGBAAt(4, 6)
	if pxInv.R != 191 || pxInv.G != 159 || pxInv.B != 155 || pxInv.A != 200 {
		t.Errorf("inverse pixel (4,6) = %+v, want {191 159 155 200}", pxInv)
	}

	// Intensity 0.0 leaves image unchanged even with inverse LUT.
	outZero := ApplyImage(src, inv, 0.0)
	pxZero := outZero.RGBAAt(4, 6)
	if pxZero.R != 64 || pxZero.G != 96 || pxZero.B != 100 || pxZero.A != 200 {
		t.Errorf("intensity 0 pixel (4,6) = %+v, want {64 96 100 200}", pxZero)
	}

	// Intensity 0.5 blends original and inverse (~128 for all channels).
	outHalf := ApplyImage(src, inv, 0.5)
	pxHalf := outHalf.RGBAAt(4, 6)
	if pxHalf.R < 126 || pxHalf.R > 129 || pxHalf.G < 126 || pxHalf.G > 129 || pxHalf.A != 200 {
		t.Errorf("intensity 0.5 pixel (4,6) = %+v, want ~{128 128 128 200}", pxHalf)
	}
}

func BenchmarkApplyImage_1080p(b *testing.B) {
	src := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i] = 120
		src.Pix[i+1] = 180
		src.Pix[i+2] = 90
		src.Pix[i+3] = 255
	}
	cube := Generate(33, color.Inverse)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ApplyImage(src, cube, 1.0)
	}
}
