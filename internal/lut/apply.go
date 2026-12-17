package lut

import (
	"image"
	stdcolor "image/color"
	"runtime"
	"sync"

	"loot/internal/color"
)

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func lerpRGB(a, b color.RGB, t float32) color.RGB {
	return color.RGB{
		R: a.R + (b.R-a.R)*t,
		G: a.G + (b.G-a.G)*t,
		B: a.B + (b.B-a.B)*t,
	}
}

func floatToUint8(v float32) uint8 {
	v = clamp01(v)
	return uint8(v*255.0 + 0.5)
}

// Sample evaluates the 3D LUT at sRGB color in [0, 1] using trilinear interpolation.
// If the cube is nil or has size < 2, it returns in unchanged.
func (c *Cube) Sample(in color.RGB) color.RGB {
	if c == nil || c.GetSize() < 2 {
		return in
	}

	size := c.GetSize()
	maxIdx := size - 1
	scale := float32(maxIdx)

	rx := clamp01(in.R) * scale
	gx := clamp01(in.G) * scale
	bx := clamp01(in.B) * scale

	r0 := int(rx)
	g0 := int(gx)
	b0 := int(bx)

	r1 := r0 + 1
	if r1 > maxIdx {
		r1 = maxIdx
	}
	g1 := g0 + 1
	if g1 > maxIdx {
		g1 = maxIdx
	}
	b1 := b0 + 1
	if b1 > maxIdx {
		b1 = maxIdx
	}

	fr := rx - float32(r0)
	fg := gx - float32(g0)
	fb := bx - float32(b0)

	pos := c.Positions
	c000 := pos[b0][g0][r0]
	c100 := pos[b0][g0][r1]
	c010 := pos[b0][g1][r0]
	c110 := pos[b0][g1][r1]
	c001 := pos[b1][g0][r0]
	c101 := pos[b1][g0][r1]
	c011 := pos[b1][g1][r0]
	c111 := pos[b1][g1][r1]

	// Interpolate along R, then G, then B.
	c00 := lerpRGB(c000, c100, fr)
	c10 := lerpRGB(c010, c110, fr)
	c01 := lerpRGB(c001, c101, fr)
	c11 := lerpRGB(c011, c111, fr)

	c0 := lerpRGB(c00, c10, fg)
	c1 := lerpRGB(c01, c11, fg)

	return lerpRGB(c0, c1, fb)
}

// ApplyImage applies cube to every pixel of src using trilinear interpolation,
// blending with the original image according to intensity in [0, 1].
// Alpha values are preserved unchanged.
func ApplyImage(src image.Image, cube *Cube, intensity float32) *image.RGBA {
	if src == nil {
		return nil
	}

	bounds := src.Bounds()
	dst := image.NewRGBA(bounds)
	w, h := bounds.Dx(), bounds.Dy()
	if w == 0 || h == 0 {
		return dst
	}

	intensity = clamp01(intensity)
	applyLUT := cube != nil && cube.GetSize() >= 2 && intensity > 0
	const inv255 = 1.0 / 255.0

	workers := runtime.NumCPU()
	if workers > h {
		workers = h
	}
	if workers < 1 {
		workers = 1
	}

	var wg sync.WaitGroup
	wg.Add(workers)

	for worker := range workers {
		yStart := bounds.Min.Y + (h*worker)/workers
		yEnd := bounds.Min.Y + (h*(worker+1))/workers

		go func(y0, y1 int) {
			defer wg.Done()

			switch img := src.(type) {
			case *image.RGBA:
				for y := y0; y < y1; y++ {
					srcRow := img.PixOffset(bounds.Min.X, y)
					dstRow := dst.PixOffset(bounds.Min.X, y)
					for x := 0; x < w; x++ {
						si := srcRow + x*4
						di := dstRow + x*4
						r, g, b, a := img.Pix[si], img.Pix[si+1], img.Pix[si+2], img.Pix[si+3]
						if applyLUT {
							r, g, b = gradePixel(cube, r, g, b, intensity, inv255)
						}
						dst.Pix[di] = r
						dst.Pix[di+1] = g
						dst.Pix[di+2] = b
						dst.Pix[di+3] = a
					}
				}
			case *image.NRGBA:
				for y := y0; y < y1; y++ {
					srcRow := img.PixOffset(bounds.Min.X, y)
					dstRow := dst.PixOffset(bounds.Min.X, y)
					for x := 0; x < w; x++ {
						si := srcRow + x*4
						di := dstRow + x*4
						r, g, b, a := img.Pix[si], img.Pix[si+1], img.Pix[si+2], img.Pix[si+3]
						if applyLUT {
							r, g, b = gradePixel(cube, r, g, b, intensity, inv255)
						}
						dst.Pix[di] = r
						dst.Pix[di+1] = g
						dst.Pix[di+2] = b
						dst.Pix[di+3] = a
					}
				}
			case *image.YCbCr:
				for y := y0; y < y1; y++ {
					dstRow := dst.PixOffset(bounds.Min.X, y)
					for x := 0; x < w; x++ {
						sx := bounds.Min.X + x
						yi := img.YOffset(sx, y)
						ci := img.COffset(sx, y)
						r, g, b := stdcolor.YCbCrToRGB(img.Y[yi], img.Cb[ci], img.Cr[ci])
						if applyLUT {
							r, g, b = gradePixel(cube, r, g, b, intensity, inv255)
						}
						di := dstRow + x*4
						dst.Pix[di] = r
						dst.Pix[di+1] = g
						dst.Pix[di+2] = b
						dst.Pix[di+3] = 255
					}
				}
			default:
				for y := y0; y < y1; y++ {
					dstRow := dst.PixOffset(bounds.Min.X, y)
					for x := 0; x < w; x++ {
						c := stdcolor.NRGBAModel.Convert(src.At(bounds.Min.X+x, y)).(stdcolor.NRGBA)
						r, g, b := c.R, c.G, c.B
						if applyLUT {
							r, g, b = gradePixel(cube, r, g, b, intensity, inv255)
						}
						di := dstRow + x*4
						dst.Pix[di] = r
						dst.Pix[di+1] = g
						dst.Pix[di+2] = b
						dst.Pix[di+3] = c.A
					}
				}
			}
		}(yStart, yEnd)
	}

	wg.Wait()
	return dst
}

func gradePixel(cube *Cube, r, g, b uint8, intensity, inv255 float32) (uint8, uint8, uint8) {
	in := color.RGB{
		R: float32(r) * inv255,
		G: float32(g) * inv255,
		B: float32(b) * inv255,
	}
	out := cube.Sample(in)
	if intensity < 1.0 {
		out = lerpRGB(in, out, intensity)
	}
	return floatToUint8(out.R), floatToUint8(out.G), floatToUint8(out.B)
}
