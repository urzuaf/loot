package library

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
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
