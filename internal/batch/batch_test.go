package batch

import (
	"image"
	stdcolor "image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"loot/internal/color"
	"loot/internal/lut"
)

func writeSolidPNG(t *testing.T, path string, c stdcolor.RGBA) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode png %s: %v", path, err)
	}
}

func writeSolidJPEG(t *testing.T, path string, c stdcolor.RGBA) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatalf("encode jpeg %s: %v", path, err)
	}
}

func decodeCenterPixel(t *testing.T, path string) stdcolor.RGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	r, g, b, a := img.At(4, 4).RGBA()
	return stdcolor.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
}

func TestApply_SingleFile(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "photo.png")
	writeSolidPNG(t, inPath, stdcolor.RGBA{R: 50, G: 100, B: 200, A: 255})

	inv := lut.Generate(9, color.Inverse)

	// 1. Explicit PNG output path.
	outPNG := filepath.Join(dir, "out", "graded.png")
	res, err := Apply(Options{
		InputPath:  inPath,
		OutputPath: outPNG,
		Cube:       inv,
		PresetName: "Inverse",
		Intensity:  1.0,
	})
	if err != nil {
		t.Fatalf("Apply(explicit png) failed: %v", err)
	}
	if res.Processed != 1 || len(res.Errors) != 0 {
		t.Fatalf("unexpected result: %+v", res)
	}
	px := decodeCenterPixel(t, outPNG)
	if px.R != 205 || px.G != 155 || px.B != 55 {
		t.Errorf("inverted PNG pixel = %+v, want {205 155 55 255}", px)
	}

	// 2. Empty OutputPath auto-names next to input without overwriting original.
	resAuto, err := Apply(Options{
		InputPath:  inPath,
		Cube:       inv,
		PresetName: "Warm Look",
		Intensity:  1.0,
	})
	if err != nil {
		t.Fatalf("Apply(auto out) failed: %v", err)
	}
	if len(resAuto.Outputs) != 1 || !strings.HasSuffix(resAuto.Outputs[0], "photo_Warm_Look.png") {
		t.Errorf("unexpected auto output path: %+v", resAuto.Outputs)
	}

	// 3. OutputPath == InputPath must fail to protect original.
	if _, err := Apply(Options{
		InputPath:  inPath,
		OutputPath: inPath,
		Cube:       inv,
		Intensity:  1.0,
	}); err == nil {
		t.Fatalf("expected error when OutputPath == InputPath")
	}
}

func TestApply_DirectoryRecursive(t *testing.T) {
	root := t.TempDir()
	inDir := filepath.Join(root, "in")
	outDir := filepath.Join(root, "out")

	writeSolidJPEG(t, filepath.Join(inDir, "a.jpg"), stdcolor.RGBA{R: 40, G: 40, B: 40, A: 255})
	writeSolidPNG(t, filepath.Join(inDir, "nested", "b.png"), stdcolor.RGBA{R: 20, G: 80, B: 160, A: 255})
	if err := os.WriteFile(filepath.Join(inDir, "readme.txt"), []byte("ignore me"), 0o644); err != nil {
		t.Fatalf("write txt: %v", err)
	}

	inv := lut.Generate(9, color.Inverse)
	res, err := Apply(Options{
		InputPath:  inDir,
		OutputPath: outDir,
		Cube:       inv,
		PresetName: "Inverse",
		Intensity:  1.0,
		Quality:    95,
		Workers:    2,
	})
	if err != nil {
		t.Fatalf("Apply(dir) failed: %v", err)
	}
	if res.Processed != 2 || res.Skipped != 1 || len(res.Errors) != 0 {
		t.Fatalf("unexpected batch result: %+v", res)
	}

	pxA := decodeCenterPixel(t, filepath.Join(outDir, "a.jpg"))
	if pxA.R < 205 {
		t.Errorf("expected inverted a.jpg R ~215, got %d", pxA.R)
	}
	pxB := decodeCenterPixel(t, filepath.Join(outDir, "nested", "b.png"))
	if pxB.R != 235 || pxB.G != 175 || pxB.B != 95 {
		t.Errorf("expected inverted nested/b.png {235 175 95}, got %+v", pxB)
	}
}

func TestApply_DirectorySafetyErrors(t *testing.T) {
	inDir := filepath.Join(t.TempDir(), "photos")
	writeSolidPNG(t, filepath.Join(inDir, "a.png"), stdcolor.RGBA{100, 100, 100, 255})
	id := lut.NewIdentity(5)

	if _, err := Apply(Options{InputPath: inDir, OutputPath: "", Cube: id, Intensity: 1}); err == nil {
		t.Errorf("expected error for empty OutputPath on directory input")
	}
	if _, err := Apply(Options{InputPath: inDir, OutputPath: inDir, Cube: id, Intensity: 1}); err == nil {
		t.Errorf("expected error when OutputPath == InputPath on directory input")
	}
}

func TestApply_PartialErrorsDoNotAbortBatch(t *testing.T) {
	root := t.TempDir()
	inDir := filepath.Join(root, "in")
	outDir := filepath.Join(root, "out")

	writeSolidPNG(t, filepath.Join(inDir, "good1.png"), stdcolor.RGBA{10, 20, 30, 255})
	writeSolidPNG(t, filepath.Join(inDir, "good2.png"), stdcolor.RGBA{40, 50, 60, 255})
	if err := os.WriteFile(filepath.Join(inDir, "corrupt.jpg"), []byte("not-a-jpeg"), 0o644); err != nil {
		t.Fatalf("write corrupt: %v", err)
	}

	res, err := Apply(Options{
		InputPath:  inDir,
		OutputPath: outDir,
		Cube:       lut.NewIdentity(5),
		Intensity:  1.0,
	})
	if err != nil {
		t.Fatalf("Apply returned fatal error: %v", err)
	}
	if res.Processed != 2 || len(res.Errors) != 1 {
		t.Fatalf("got Processed=%d Errors=%d, want Processed=2 Errors=1", res.Processed, len(res.Errors))
	}
}
