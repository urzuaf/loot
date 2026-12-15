package ui

import (
	"bytes"
	"encoding/json"
	"image"
	stdcolor "image/color"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hpa/internal/library"
	"hpa/internal/lut"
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

func makeExportRequest(t *testing.T, presetID, intensity string, imgBytes []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if err := mw.WriteField("preset_id", presetID); err != nil {
		t.Fatalf("write preset_id: %v", err)
	}
	if intensity != "" {
		if err := mw.WriteField("intensity", intensity); err != nil {
			t.Fatalf("write intensity: %v", err)
		}
	}
	part, err := mw.CreateFormFile("image", "sample.png")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(imgBytes); err != nil {
		t.Fatalf("write image bytes: %v", err)
	}
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/export", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func TestServer_ExportNativeJPEG(t *testing.T) {
	presetsDir := filepath.Join(t.TempDir(), "presets")
	cacheDir := filepath.Join(t.TempDir(), "cache")
	if err := os.MkdirAll(presetsDir, 0o755); err != nil {
		t.Fatalf("mkdir presets: %v", err)
	}
	if err := os.WriteFile(filepath.Join(presetsDir, "bright.xmp"), []byte(testXMP), 0o644); err != nil {
		t.Fatalf("write xmp: %v", err)
	}

	srv, res, err := NewServer(library.SyncOptions{
		PresetsDir: presetsDir,
		CacheDir:   cacheDir,
		LUTSize:    9,
	})
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	handler, err := srv.Handler()
	if err != nil {
		t.Fatalf("Handler failed: %v", err)
	}
	presetID := res.Entries[0].ID

	// Build a solid mid-gray 16x16 PNG in memory.
	srcImg := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			srcImg.SetRGBA(x, y, stdcolor.RGBA{R: 120, G: 120, B: 120, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, srcImg); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	// 1. Export with full intensity brightens the mid-gray pixel (Exposure2012=+0.50).
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, makeExportRequest(t, presetID, "1.0", pngBuf.Bytes()))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/export status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Errorf("Content-Type = %q, want image/jpeg", ct)
	}
	outImg, err := jpeg.Decode(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("decode exported JPEG: %v", err)
	}
	r16, _, _, _ := outImg.At(8, 8).RGBA()
	if uint8(r16>>8) <= 130 {
		t.Errorf("expected +0.50 EV preset to brighten mid-gray 120, got %d", uint8(r16>>8))
	}

	// 2. Export with intensity=0 preserves original mid-gray (~120).
	recZero := httptest.NewRecorder()
	handler.ServeHTTP(recZero, makeExportRequest(t, presetID, "0", pngBuf.Bytes()))
	if recZero.Code != http.StatusOK {
		t.Fatalf("POST /api/export (intensity=0) status = %d, want 200", recZero.Code)
	}
	outZero, err := jpeg.Decode(bytes.NewReader(recZero.Body.Bytes()))
	if err != nil {
		t.Fatalf("decode intensity=0 JPEG: %v", err)
	}
	rZero, _, _, _ := outZero.At(8, 8).RGBA()
	if diff := int(rZero>>8) - 120; diff < -3 || diff > 3 {
		t.Errorf("intensity=0 should preserve ~120 gray, got %d", uint8(rZero>>8))
	}

	// 3. Invalid image payload returns 400 Bad Request.
	recBad := httptest.NewRecorder()
	handler.ServeHTTP(recBad, makeExportRequest(t, presetID, "", []byte("not-an-image")))
	if recBad.Code != http.StatusBadRequest {
		t.Errorf("corrupt image status = %d, want 400", recBad.Code)
	}

	// 4. Unknown preset_id returns 404 Not Found.
	rec404 := httptest.NewRecorder()
	handler.ServeHTTP(rec404, makeExportRequest(t, "unknown-id", "", pngBuf.Bytes()))
	if rec404.Code != http.StatusNotFound {
		t.Errorf("unknown preset status = %d, want 404", rec404.Code)
	}
}

func TestServer_GetLUT_RGBA32F(t *testing.T) {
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
	handler, err := srv.Handler()
	if err != nil {
		t.Fatalf("Handler failed: %v", err)
	}
	id := res.Entries[0].ID

	// 1. format=rgba32f returns raw binary payload with X-LUT-Size header.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/lut/"+id+"?format=rgba32f", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET ?format=rgba32f status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Errorf("Content-Type = %q, want application/octet-stream", ct)
	}
	if sz := rec.Header().Get("X-LUT-Size"); sz != "5" {
		t.Errorf("X-LUT-Size = %q, want 5", sz)
	}
	if rec.Body.Len() != 5*5*5*16 {
		t.Fatalf("body len = %d, want %d", rec.Body.Len(), 5*5*5*16)
	}
	parsed, err := lut.ParseRGBA32F(bytes.NewReader(rec.Body.Bytes()))
	if err != nil || parsed.GetSize() != 5 {
		t.Fatalf("ParseRGBA32F on response failed: parsed=%v err=%v", parsed, err)
	}

	// 2. format=cube still returns text .cube.
	recCube := httptest.NewRecorder()
	handler.ServeHTTP(recCube, httptest.NewRequest(http.MethodGet, "/api/lut/"+id+"?format=cube", nil))
	if recCube.Code != http.StatusOK || !strings.Contains(recCube.Body.String(), "LUT_3D_SIZE 5") {
		t.Errorf("GET ?format=cube unexpected response: status=%d", recCube.Code)
	}

	// 3. Unknown format returns 400 Bad Request.
	recBad := httptest.NewRecorder()
	handler.ServeHTTP(recBad, httptest.NewRequest(http.MethodGet, "/api/lut/"+id+"?format=invalid", nil))
	if recBad.Code != http.StatusBadRequest {
		t.Errorf("GET ?format=invalid status = %d, want 400", recBad.Code)
	}
}
