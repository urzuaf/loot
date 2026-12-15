package library

import (
	"path/filepath"
	"strings"
	"testing"

	"hpa/internal/color"
	"hpa/internal/lut"
)

func TestResolvePreset_DirectFiles(t *testing.T) {
	dir := t.TempDir()
	xmpPath := filepath.Join(dir, "direct.xmp")
	cubePath := filepath.Join(dir, "direct.cube")
	txtPath := filepath.Join(dir, "notes.txt")

	writeTestFile(t, xmpPath, sampleXMP("Direct Warm", 0.5))
	writeTestFile(t, cubePath, lut.ToDotCube(lut.Generate(5, color.Inverse), "Direct Inv"))
	writeTestFile(t, txtPath, "hello")

	opts := SyncOptions{
		PresetsDir: filepath.Join(dir, "presets"),
		CacheDir:   filepath.Join(dir, "cache"),
		LUTSize:    5,
	}

	gotXMP, err := ResolvePreset(xmpPath, opts)
	if err != nil {
		t.Fatalf("ResolvePreset(xmp) failed: %v", err)
	}
	if gotXMP.Name != "Direct Warm" || gotXMP.Cube == nil || gotXMP.Cube.GetSize() != 5 {
		t.Errorf("unexpected XMP resolution: %+v", gotXMP)
	}

	gotCube, err := ResolvePreset(cubePath, opts)
	if err != nil {
		t.Fatalf("ResolvePreset(cube) failed: %v", err)
	}
	if gotCube.Cube == nil || gotCube.Cube.GetSize() != 5 {
		t.Errorf("unexpected .cube resolution: %+v", gotCube)
	}

	if _, err := ResolvePreset(txtPath, opts); err == nil {
		t.Fatalf("expected error for unsupported .txt extension, got nil")
	}
}

func TestResolvePreset_LibraryCascade(t *testing.T) {
	presetsDir := filepath.Join(t.TempDir(), "presets")
	cacheDir := filepath.Join(t.TempDir(), "cache")

	writeTestFile(t, filepath.Join(presetsDir, "film", "warm.xmp"), sampleXMP("Warm Sunset", 0.5))
	writeTestFile(t, filepath.Join(presetsDir, "cool.xmp"), sampleXMP("Arctic Cool", -0.3))

	opts := SyncOptions{
		PresetsDir: presetsDir,
		CacheDir:   cacheDir,
		LUTSize:    5,
	}

	cases := []struct {
		ref      string
		wantName string
	}{
		{"film/warm.xmp", "Warm Sunset"},
		{"film/warm", "Warm Sunset"},
		{"FILM/WARM", "Warm Sunset"},
		{"warm sunset", "Warm Sunset"},
		{"cool", "Arctic Cool"},
	}

	for _, tc := range cases {
		t.Run(tc.ref, func(t *testing.T) {
			got, err := ResolvePreset(tc.ref, opts)
			if err != nil {
				t.Fatalf("ResolvePreset(%q) failed: %v", tc.ref, err)
			}
			if got.Name != tc.wantName {
				t.Errorf("Name = %q, want %q", got.Name, tc.wantName)
			}
			if got.Cube == nil || got.Cube.GetSize() != 5 {
				t.Errorf("expected valid 5^3 cube, got %v", got.Cube)
			}
		})
	}
}

func TestResolvePreset_AmbiguousAndNotFound(t *testing.T) {
	presetsDir := filepath.Join(t.TempDir(), "presets")
	cacheDir := filepath.Join(t.TempDir(), "cache")

	writeTestFile(t, filepath.Join(presetsDir, "film", "warm.xmp"), sampleXMP("Warm Film", 0.4))
	writeTestFile(t, filepath.Join(presetsDir, "portrait", "warm.xmp"), sampleXMP("Warm Portrait", 0.6))

	opts := SyncOptions{
		PresetsDir: presetsDir,
		CacheDir:   cacheDir,
		LUTSize:    5,
	}

	// Base name "warm" matches two presets in different folders -> ambiguous error listing both.
	_, err := ResolvePreset("warm", opts)
	if err == nil {
		t.Fatalf("expected ambiguity error for 'warm', got nil")
	}
	if !strings.Contains(err.Error(), "film/warm.xmp") || !strings.Contains(err.Error(), "portrait/warm.xmp") {
		t.Errorf("ambiguity error should list matching relative paths, got: %v", err)
	}

	// Exact relative path disambiguates cleanly.
	got, err := ResolvePreset("portrait/warm", opts)
	if err != nil {
		t.Fatalf("ResolvePreset('portrait/warm') failed: %v", err)
	}
	if got.Name != "Warm Portrait" {
		t.Errorf("Name = %q, want 'Warm Portrait'", got.Name)
	}

	// Non-existent preset returns clear error.
	if _, err := ResolvePreset("does-not-exist", opts); err == nil {
		t.Fatalf("expected not found error, got nil")
	}
}
