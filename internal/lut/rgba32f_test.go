package lut

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"loot/internal/color"
)

func TestRGBA32F_RoundTripBitExact(t *testing.T) {
	orig := Generate(5, color.Inverse)

	raw, err := ToRGBA32F(orig)
	if err != nil {
		t.Fatalf("ToRGBA32F failed: %v", err)
	}

	const wantBytes = 5 * 5 * 5 * 16
	if len(raw) != wantBytes {
		t.Fatalf("len(raw) = %d, want %d", len(raw), wantBytes)
	}

	// Verify every 4th float32 (alpha) is exactly 1.0 in IEEE 754 little-endian.
	wantAlphaBits := math.Float32bits(1.0)
	for off := 0; off < len(raw); off += 16 {
		alphaBits := binary.LittleEndian.Uint32(raw[off+12 : off+16])
		if alphaBits != wantAlphaBits {
			t.Fatalf("offset %d: alpha bits = 0x%08x, want 0x%08x (1.0)", off, alphaBits, wantAlphaBits)
		}
	}

	parsed, err := ParseRGBA32F(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseRGBA32F failed: %v", err)
	}
	if parsed.GetSize() != orig.GetSize() {
		t.Fatalf("parsed size = %d, want %d", parsed.GetSize(), orig.GetSize())
	}

	size := orig.GetSize()
	for b := range size {
		for g := range size {
			for r := range size {
				got := parsed.Positions[b][g][r]
				want := orig.Positions[b][g][r]
				if math.Float32bits(got.R) != math.Float32bits(want.R) ||
					math.Float32bits(got.G) != math.Float32bits(want.G) ||
					math.Float32bits(got.B) != math.Float32bits(want.B) {
					t.Fatalf("bit mismatch at [%d][%d][%d]: got %+v, want %+v", b, g, r, got, want)
				}
			}
		}
	}
}

func TestToRGBA32F_Errors(t *testing.T) {
	if _, err := ToRGBA32F(nil); err == nil {
		t.Errorf("expected error for nil cube")
	}
	if _, err := ToRGBA32F(&Cube{}); err == nil {
		t.Errorf("expected error for empty cube")
	}
}

func TestParseRGBA32F_Errors(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{name: "empty", data: nil},
		{name: "truncated not multiple of 16", data: make([]byte, 15)},
		{name: "1 point (size 1 < 2)", data: make([]byte, 16)},
		{name: "2 points (not perfect cube)", data: make([]byte, 32)},
		{name: "10 points (not perfect cube)", data: make([]byte, 160)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseRGBA32F(bytes.NewReader(tc.data)); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestLoadRGBA32F_File(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "id.rgba32f")

	raw, err := ToRGBA32F(NewIdentity(3))
	if err != nil {
		t.Fatalf("ToRGBA32F failed: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write rgba32f: %v", err)
	}

	c, err := LoadRGBA32F(path)
	if err != nil {
		t.Fatalf("LoadRGBA32F failed: %v", err)
	}
	if c.GetSize() != 3 {
		t.Fatalf("size = %d, want 3", c.GetSize())
	}

	if _, err := LoadRGBA32F(filepath.Join(dir, "missing.rgba32f")); err == nil {
		t.Fatalf("expected error for missing file")
	}
}

func BenchmarkParseDotCube_33(b *testing.B) {
	cube := Generate(33, color.Inverse)
	text := ToDotCube(cube, "Bench")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseDotCube(strings.NewReader(text)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseRGBA32F_33(b *testing.B) {
	cube := Generate(33, color.Inverse)
	raw, err := ToRGBA32F(cube)
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseRGBA32F(bytes.NewReader(raw)); err != nil {
			b.Fatal(err)
		}
	}
}
