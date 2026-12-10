package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hpa/internal/library"
)

const testXMP = `<x:xmpmeta xmlns:x="adobe:ns:meta/">
 <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <rdf:Description rdf:about=""
    xmlns:crs="http://ns.adobe.com/camera-raw-settings/1.0/"
    crs:Exposure2012="+0.50">
   <crs:Name><rdf:Alt><rdf:li xml:lang="x-default">Test Warm</rdf:li></rdf:Alt></crs:Name>
  </rdf:Description>
 </rdf:RDF>
</x:xmpmeta>`

func TestServer_Endpoints(t *testing.T) {
	presetsDir := filepath.Join(t.TempDir(), "presets")
	cacheDir := filepath.Join(t.TempDir(), "cache")

	if err := os.MkdirAll(presetsDir, 0o755); err != nil {
		t.Fatalf("mkdir presets: %v", err)
	}
	if err := os.WriteFile(filepath.Join(presetsDir, "warm.xmp"), []byte(testXMP), 0o644); err != nil {
		t.Fatalf("write xmp: %v", err)
	}

	srv, res, err := NewServer(library.SyncOptions{
		PresetsDir: presetsDir,
		CacheDir:   cacheDir,
		LUTSize:    5,
	})
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	if res.Generated != 1 || len(res.Entries) != 1 {
		t.Fatalf("unexpected initial sync: %+v", res)
	}

	handler, err := srv.Handler()
	if err != nil {
		t.Fatalf("Handler failed: %v", err)
	}

	// 1. GET / serves embedded HTML.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `id="glCanvas"`) {
		t.Errorf("GET / body missing glCanvas")
	}

	// 2. GET /api/presets lists the synced preset.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/presets", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/presets status = %d, want 200", rec.Code)
	}
	var list presetsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode /api/presets: %v", err)
	}
	if len(list.Presets) != 1 || list.Presets[0].Name != "Test Warm" {
		t.Fatalf("unexpected presets response: %+v", list)
	}
	presetID := list.Presets[0].ID

	// 3. GET /api/lut/{id} returns the .cube file.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/lut/"+presetID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/lut/%s status = %d, want 200", presetID, rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "LUT_3D_SIZE 5") {
		t.Errorf("expected LUT_3D_SIZE 5 in .cube body")
	}

	// 4. GET /api/lut/unknown returns 404.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/lut/does-not-exist", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /api/lut/does-not-exist status = %d, want 404", rec.Code)
	}

	// 5. POST /api/sync picks up a newly added preset.
	secondXMP := strings.ReplaceAll(testXMP, "Test Warm", "Test Cool")
	if err := os.WriteFile(filepath.Join(presetsDir, "cool.xmp"), []byte(secondXMP), 0o644); err != nil {
		t.Fatalf("write second xmp: %v", err)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/sync", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/sync status = %d, want 200", rec.Code)
	}
	var syncResp struct {
		Presets   []presetDTO `json:"presets"`
		Generated int         `json:"generated"`
		Cached    int         `json:"cached"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &syncResp); err != nil {
		t.Fatalf("decode /api/sync: %v", err)
	}
	if syncResp.Generated != 1 || syncResp.Cached != 1 || len(syncResp.Presets) != 2 {
		t.Fatalf("unexpected /api/sync response: %+v", syncResp)
	}
}
