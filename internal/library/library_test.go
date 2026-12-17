package library

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"loot/internal/color"
	"loot/internal/lut"
)

func sampleXMP(name string, exposure float32) string {
	return fmt.Sprintf(`<x:xmpmeta xmlns:x="adobe:ns:meta/">
 <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <rdf:Description rdf:about=""
    xmlns:crs="http://ns.adobe.com/camera-raw-settings/1.0/"
    crs:Exposure2012="%.2f">
   <crs:Name><rdf:Alt><rdf:li xml:lang="x-default">%s</rdf:li></rdf:Alt></crs:Name>
  </rdf:Description>
 </rdf:RDF>
</x:xmpmeta>`, exposure, name)
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestSync_GenerateCacheUpdateAndRemove(t *testing.T) {
	presetsDir := filepath.Join(t.TempDir(), "presets")
	cacheDir := filepath.Join(t.TempDir(), "cache")

	p1 := filepath.Join(presetsDir, "warm.xmp")
	p2 := filepath.Join(presetsDir, "film", "bw.xmp")
	writeTestFile(t, p1, sampleXMP("Warm Look", 0.5))
	writeTestFile(t, p2, sampleXMP("Black and White", -0.2))

	opts := SyncOptions{
		PresetsDir:    presetsDir,
		CacheDir:      cacheDir,
		LUTSize:       5,
		EngineVersion: "0.1.0",
	}

	// 1. First sync generates both LUTs.
	res, err := Sync(opts)
	if err != nil {
		t.Fatalf("first Sync failed: %v", err)
	}
	if res.Generated != 2 || res.Cached != 0 || res.Removed != 0 || len(res.Entries) != 2 {
		t.Fatalf("first Sync = %+v, want Generated=2 Cached=0 Removed=0 Entries=2", res)
	}
	// Entries should be sorted alphabetically by Name.
	if res.Entries[0].Name != "Black and White" || res.Entries[1].Name != "Warm Look" {
		t.Errorf("unexpected entry order: %+v", res.Entries)
	}
	for _, e := range res.Entries {
		if !fileExists(e.CubePath) {
			t.Errorf("expected cube file at %s", e.CubePath)
		}
	}

	// 2. Second sync with no changes hits fast-path cache.
	res2, err := Sync(opts)
	if err != nil {
		t.Fatalf("second Sync failed: %v", err)
	}
	if res2.Generated != 0 || res2.Cached != 2 || res2.Removed != 0 {
		t.Fatalf("second Sync = %+v, want Generated=0 Cached=2 Removed=0", res2)
	}

	// 3. Touching mod_time without changing content hits SHA-256 cache.
	future := time.Now().Add(10 * time.Second)
	if err := os.Chtimes(p1, future, future); err != nil {
		t.Fatalf("chtimes failed: %v", err)
	}
	res3, err := Sync(opts)
	if err != nil {
		t.Fatalf("third Sync failed: %v", err)
	}
	if res3.Generated != 0 || res3.Cached != 2 {
		t.Fatalf("touch Sync = %+v, want Generated=0 Cached=2", res3)
	}

	// 4. Modifying content regenerates only the changed preset and deletes its old .cube.
	oldWarmCube := res.Entries[1].CubePath
	writeTestFile(t, p1, sampleXMP("Warm Look v2", 1.2))
	res4, err := Sync(opts)
	if err != nil {
		t.Fatalf("fourth Sync failed: %v", err)
	}
	if res4.Generated != 1 || res4.Cached != 1 || res4.Removed != 0 {
		t.Fatalf("modify Sync = %+v, want Generated=1 Cached=1 Removed=0", res4)
	}
	if fileExists(oldWarmCube) {
		t.Errorf("expected obsolete cube %s to be deleted", oldWarmCube)
	}

	// 5. Deleting a preset removes its index entry and orphan .cube file.
	bwCube := res4.Entries[0].CubePath
	if err := os.Remove(p2); err != nil {
		t.Fatalf("remove %s: %v", p2, err)
	}
	res5, err := Sync(opts)
	if err != nil {
		t.Fatalf("fifth Sync failed: %v", err)
	}
	if res5.Generated != 0 || res5.Cached != 1 || res5.Removed != 1 || len(res5.Entries) != 1 {
		t.Fatalf("delete Sync = %+v, want Generated=0 Cached=1 Removed=1 Entries=1", res5)
	}
	if fileExists(bwCube) {
		t.Errorf("expected deleted preset cube %s to be removed", bwCube)
	}
}

func TestSync_EngineVersionInvalidatesCache(t *testing.T) {
	presetsDir := filepath.Join(t.TempDir(), "presets")
	cacheDir := filepath.Join(t.TempDir(), "cache")

	writeTestFile(t, filepath.Join(presetsDir, "a.xmp"), sampleXMP("Preset A", 0.3))

	opts := SyncOptions{
		PresetsDir:    presetsDir,
		CacheDir:      cacheDir,
		LUTSize:       5,
		EngineVersion: "0.1.0",
	}
	if _, err := Sync(opts); err != nil {
		t.Fatalf("initial Sync failed: %v", err)
	}

	opts.EngineVersion = "0.2.0"
	res, err := Sync(opts)
	if err != nil {
		t.Fatalf("engine bump Sync failed: %v", err)
	}
	if res.Generated != 1 || res.Cached != 0 {
		t.Fatalf("engine bump Sync = %+v, want Generated=1 Cached=0", res)
	}
}

func TestSync_InvalidXMPDoesNotAbortOtherPresets(t *testing.T) {
	presetsDir := filepath.Join(t.TempDir(), "presets")
	cacheDir := filepath.Join(t.TempDir(), "cache")

	writeTestFile(t, filepath.Join(presetsDir, "good.xmp"), sampleXMP("Good Preset", 0.5))
	writeTestFile(t, filepath.Join(presetsDir, "broken.xmp"), "<not-valid-xml>")

	res, err := Sync(SyncOptions{
		PresetsDir:    presetsDir,
		CacheDir:      cacheDir,
		LUTSize:       5,
		EngineVersion: "0.1.0",
	})
	if err != nil {
		t.Fatalf("Sync returned fatal error: %v", err)
	}
	if res.Generated != 1 || len(res.Entries) != 1 || len(res.Errors) != 1 {
		t.Fatalf("Sync = %+v, want Generated=1 Entries=1 Errors=1", res)
	}
}

func TestSync_CubeInputAndMixedLibrary(t *testing.T) {
	presetsDir := filepath.Join(t.TempDir(), "presets")
	cacheDir := filepath.Join(t.TempDir(), "cache")

	writeTestFile(t, filepath.Join(presetsDir, "warm.xmp"), sampleXMP("Warm XMP", 0.4))
	writeTestFile(t, filepath.Join(presetsDir, "film", "inverse.cube"), lut.ToDotCube(lut.Generate(3, color.Inverse), "Inverse Look"))
	writeTestFile(t, filepath.Join(presetsDir, "plain.cube"), "LUT_3D_SIZE 2\n0 0 0\n1 0 0\n0 1 0\n1 1 0\n0 0 1\n1 0 1\n0 1 1\n1 1 1\n")
	writeTestFile(t, filepath.Join(presetsDir, "broken.cube"), "LUT_3D_SIZE 2\n0 0 0\n")

	res, err := Sync(SyncOptions{
		PresetsDir:    presetsDir,
		CacheDir:      cacheDir,
		LUTSize:       5,
		EngineVersion: "0.1.0",
	})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if res.Generated != 3 || len(res.Entries) != 3 || len(res.Errors) != 1 {
		t.Fatalf("Sync = %+v, want Generated=3 Entries=3 Errors=1", res)
	}

	// Sorted alphabetically: Inverse Look (cube), plain (cube fallback), Warm XMP (xmp).
	if res.Entries[0].Name != "Inverse Look" || res.Entries[0].Format != "cube" {
		t.Errorf("entry[0] = %+v, want Inverse Look (cube)", res.Entries[0])
	}
	if res.Entries[1].Name != "plain" || res.Entries[1].Format != "cube" {
		t.Errorf("entry[1] = %+v, want plain (cube)", res.Entries[1])
	}
	if res.Entries[2].Name != "Warm XMP" || res.Entries[2].Format != "xmp" {
		t.Errorf("entry[2] = %+v, want Warm XMP (xmp)", res.Entries[2])
	}
	for _, e := range res.Entries {
		if e.SourcePath == "" || !fileExists(e.CubePath) {
			t.Errorf("entry missing paths: %+v", e)
		}
	}
}

func TestSync_EngineBumpDoesNotInvalidateCubeInput(t *testing.T) {
	presetsDir := filepath.Join(t.TempDir(), "presets")
	cacheDir := filepath.Join(t.TempDir(), "cache")

	writeTestFile(t, filepath.Join(presetsDir, "a.xmp"), sampleXMP("Preset A", 0.3))
	writeTestFile(t, filepath.Join(presetsDir, "inv.cube"), lut.ToDotCube(lut.Generate(3, color.Inverse), "Inverse"))

	opts := SyncOptions{
		PresetsDir:    presetsDir,
		CacheDir:      cacheDir,
		LUTSize:       5,
		EngineVersion: "0.1.0",
	}
	res1, err := Sync(opts)
	if err != nil {
		t.Fatalf("initial Sync failed: %v", err)
	}
	if res1.Generated != 2 || res1.Cached != 0 {
		t.Fatalf("initial Sync = %+v, want Generated=2 Cached=0", res1)
	}

	// Engine bump should regenerate only the .xmp while keeping the .cube cached.
	opts.EngineVersion = "0.2.0"
	res2, err := Sync(opts)
	if err != nil {
		t.Fatalf("engine bump Sync failed: %v", err)
	}
	if res2.Generated != 1 || res2.Cached != 1 {
		t.Fatalf("engine bump Sync = %+v, want Generated=1 Cached=1", res2)
	}
}

func TestSync_GeneratesAndCleansRGBA32FCache(t *testing.T) {
	presetsDir := filepath.Join(t.TempDir(), "presets")
	cacheDir := filepath.Join(t.TempDir(), "cache")

	xmpPath := filepath.Join(presetsDir, "warm.xmp")
	cubeInPath := filepath.Join(presetsDir, "inv.cube")
	writeTestFile(t, xmpPath, sampleXMP("Warm XMP", 0.5))
	writeTestFile(t, cubeInPath, lut.ToDotCube(lut.Generate(3, color.Inverse), "Inverse 3"))

	opts := SyncOptions{
		PresetsDir:    presetsDir,
		CacheDir:      cacheDir,
		LUTSize:       5,
		EngineVersion: "0.1.0",
	}

	res, err := Sync(opts)
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if len(res.Entries) != 2 {
		t.Fatalf("len(Entries) = %d, want 2", len(res.Entries))
	}

	// Entries sorted: Inverse 3 (3^3), Warm XMP (5^3).
	eCube, eXMP := res.Entries[0], res.Entries[1]
	if eCube.LUTSize != 3 || !fileExists(eCube.RGBA32FPath) {
		t.Fatalf("unexpected cube entry: %+v", eCube)
	}
	if eXMP.LUTSize != 5 || !fileExists(eXMP.RGBA32FPath) {
		t.Fatalf("unexpected xmp entry: %+v", eXMP)
	}
	loaded, err := lut.LoadRGBA32F(eXMP.RGBA32FPath)
	if err != nil || loaded.GetSize() != 5 {
		t.Fatalf("LoadRGBA32F(%s) = %v, err=%v", eXMP.RGBA32FPath, loaded, err)
	}

	// Deleting only the .rgba32f file must trigger regeneration for that preset.
	if err := os.Remove(eXMP.RGBA32FPath); err != nil {
		t.Fatalf("remove rgba32f: %v", err)
	}
	res2, err := Sync(opts)
	if err != nil {
		t.Fatalf("second Sync failed: %v", err)
	}
	if res2.Generated != 1 || res2.Cached != 1 {
		t.Fatalf("missing rgba32f Sync = %+v, want Generated=1 Cached=1", res2)
	}

	// Deleting the source .xmp must clean up its orphan .rgba32f as well.
	oldRGBA := res2.Entries[1].RGBA32FPath
	if err := os.Remove(xmpPath); err != nil {
		t.Fatalf("remove xmp: %v", err)
	}
	if _, err := Sync(opts); err != nil {
		t.Fatalf("cleanup Sync failed: %v", err)
	}
	if fileExists(oldRGBA) {
		t.Errorf("expected orphan %s to be deleted", oldRGBA)
	}
}

func TestSync_MoveBetweenFoldersReusesCache(t *testing.T) {
	presetsDir := filepath.Join(t.TempDir(), "presets")
	cacheDir := filepath.Join(t.TempDir(), "cache")

	srcPath := filepath.Join(presetsDir, "warm.xmp")
	writeTestFile(t, srcPath, sampleXMP("Warm Look", 0.5))

	opts := SyncOptions{
		PresetsDir:    presetsDir,
		CacheDir:      cacheDir,
		LUTSize:       5,
		EngineVersion: "0.1.0",
	}

	res1, err := Sync(opts)
	if err != nil {
		t.Fatalf("initial Sync failed: %v", err)
	}
	if res1.Generated != 1 || len(res1.Entries) != 1 {
		t.Fatalf("initial Sync = %+v", res1)
	}
	origCube := res1.Entries[0].CubePath
	origRGBA := res1.Entries[0].RGBA32FPath

	// Move preset into a subfolder without changing its bytes.
	movedPath := filepath.Join(presetsDir, "film", "warm.xmp")
	if err := os.MkdirAll(filepath.Dir(movedPath), 0o755); err != nil {
		t.Fatalf("mkdir film: %v", err)
	}
	if err := os.Rename(srcPath, movedPath); err != nil {
		t.Fatalf("rename preset: %v", err)
	}

	res2, err := Sync(opts)
	if err != nil {
		t.Fatalf("post-move Sync failed: %v", err)
	}
	if res2.Generated != 0 || res2.Cached != 1 || len(res2.Entries) != 1 {
		t.Fatalf("post-move Sync = %+v, want Generated=0 Cached=1", res2)
	}
	if res2.Entries[0].RelPath != "film/warm.xmp" {
		t.Errorf("RelPath = %q, want film/warm.xmp", res2.Entries[0].RelPath)
	}
	if res2.Entries[0].CubePath != origCube || res2.Entries[0].RGBA32FPath != origRGBA {
		t.Errorf("expected cached LUT files to be reused: got (%s, %s), want (%s, %s)",
			res2.Entries[0].CubePath, res2.Entries[0].RGBA32FPath, origCube, origRGBA)
	}
	if !fileExists(origCube) || !fileExists(origRGBA) {
		t.Errorf("reused cache files should still exist on disk")
	}
}
