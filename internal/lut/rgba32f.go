package lut

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"

	"loot/internal/color"
)

const bytesPerRGBA32FPoint = 16 // 4 * float32 (R, G, B, 1.0)

// ToRGBA32F serializes a 3D LUT into raw IEEE 754 little-endian RGBA float32 bytes
// (16 * N^3 bytes, B -> G -> R order, alpha = 1.0) ready for direct GPU upload.
func ToRGBA32F(c *Cube) ([]byte, error) {
	if c == nil || c.GetSize() < 2 {
		return nil, fmt.Errorf("invalid cube: size must be at least 2")
	}

	size := c.GetSize()
	buf := make([]byte, size*size*size*bytesPerRGBA32FPoint)
	alphaBits := math.Float32bits(1.0)

	off := 0
	for b := range size {
		for g := range size {
			for r := range size {
				p := c.Positions[b][g][r]
				binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(p.R))
				binary.LittleEndian.PutUint32(buf[off+4:off+8], math.Float32bits(p.G))
				binary.LittleEndian.PutUint32(buf[off+8:off+12], math.Float32bits(p.B))
				binary.LittleEndian.PutUint32(buf[off+12:off+16], alphaBits)
				off += bytesPerRGBA32FPoint
			}
		}
	}
	return buf, nil
}

// ParseRGBA32F decodes a raw IEEE 754 little-endian RGBA float32 3D LUT from r.
// The cube dimension N is deduced from the exact byte length (16 * N^3, N >= 2).
func ParseRGBA32F(r io.Reader) (*Cube, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("reading rgba32f data: %w", err)
	}
	if len(data) == 0 || len(data)%bytesPerRGBA32FPoint != 0 {
		return nil, fmt.Errorf("invalid rgba32f byte length %d (must be a non-zero multiple of %d)", len(data), bytesPerRGBA32FPoint)
	}

	points := len(data) / bytesPerRGBA32FPoint
	size := int(math.Round(math.Cbrt(float64(points))))
	if size < 2 || size*size*size != points {
		return nil, fmt.Errorf("invalid rgba32f point count %d (must be N^3 with N >= 2)", points)
	}

	cube := CreateCube(size)
	off := 0
	for b := range size {
		for g := range size {
			for r := range size {
				cube.Positions[b][g][r] = color.RGB{
					R: math.Float32frombits(binary.LittleEndian.Uint32(data[off : off+4])),
					G: math.Float32frombits(binary.LittleEndian.Uint32(data[off+4 : off+8])),
					B: math.Float32frombits(binary.LittleEndian.Uint32(data[off+8 : off+12])),
				}
				off += bytesPerRGBA32FPoint
			}
		}
	}
	return cube, nil
}

// LoadRGBA32F reads and parses a raw .rgba32f 3D LUT file from disk.
func LoadRGBA32F(path string) (*Cube, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening rgba32f file %s: %w", path, err)
	}
	defer f.Close()

	c, err := ParseRGBA32F(f)
	if err != nil {
		return nil, fmt.Errorf("parsing rgba32f file %s: %w", path, err)
	}
	return c, nil
}
