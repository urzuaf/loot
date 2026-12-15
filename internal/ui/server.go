package ui

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io/fs"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"hpa/internal/library"
	"hpa/internal/lut"
	"hpa/internal/meta"
)

//go:embed web/*
var webFiles embed.FS

// Server serves the two-panel real-time preview UI and its JSON/LUT API.
type Server struct {
	syncOpts library.SyncOptions

	mu      sync.RWMutex
	entries []library.Entry
	byID    map[string]library.Entry
}

// NewServer creates a UI server and performs an initial library sync.
func NewServer(opts library.SyncOptions) (*Server, *library.SyncResult, error) {
	s := &Server{
		syncOpts: opts,
		byID:     make(map[string]library.Entry),
	}
	res, err := s.Sync()
	if err != nil {
		return nil, nil, err
	}
	return s, res, nil
}

// Sync refreshes the cached LUT library from disk.
func (s *Server) Sync() (*library.SyncResult, error) {
	res, err := library.Sync(s.syncOpts)
	if err != nil {
		return nil, err
	}

	byID := make(map[string]library.Entry, len(res.Entries))
	for _, e := range res.Entries {
		byID[e.ID] = e
	}

	s.mu.Lock()
	s.entries = res.Entries
	s.byID = byID
	s.mu.Unlock()

	return res, nil
}

// Handler returns the configured HTTP handler for the UI and API.
func (s *Server) Handler() (http.Handler, error) {
	webSub, err := fs.Sub(webFiles, "web")
	if err != nil {
		return nil, fmt.Errorf("loading embedded web assets: %w", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/presets", s.handleListPresets)
	mux.HandleFunc("POST /api/sync", s.handleSync)
	mux.HandleFunc("GET /api/lut/{id}", s.handleGetLUT)
	mux.HandleFunc("POST /api/export", s.handleExport)
	mux.Handle("GET /", http.FileServer(http.FS(webSub)))
	return mux, nil
}

type presetDTO struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	RelPath string `json:"rel_path"`
}

type presetsResponse struct {
	AppName       string      `json:"app_name"`
	AppVersion    string      `json:"app_version"`
	EngineVersion string      `json:"engine_version"`
	Presets       []presetDTO `json:"presets"`
}

func (s *Server) snapshotPresets() []presetDTO {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]presetDTO, len(s.entries))
	for i, e := range s.entries {
		out[i] = presetDTO{
			ID:      e.ID,
			Name:    e.Name,
			RelPath: e.RelPath,
		}
	}
	return out
}

func (s *Server) handleListPresets(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, presetsResponse{
		AppName:       meta.AppName,
		AppVersion:    meta.AppVersion,
		EngineVersion: meta.EngineVersion,
		Presets:       s.snapshotPresets(),
	})
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	res, err := s.Sync()
	if err != nil {
		http.Error(w, fmt.Sprintf("sync failed: %v", err), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, struct {
		presetsResponse
		Generated int `json:"generated"`
		Cached    int `json:"cached"`
		Removed   int `json:"removed"`
		Errors    int `json:"errors"`
	}{
		presetsResponse: presetsResponse{
			AppName:       meta.AppName,
			AppVersion:    meta.AppVersion,
			EngineVersion: meta.EngineVersion,
			Presets:       s.snapshotPresets(),
		},
		Generated: res.Generated,
		Cached:    res.Cached,
		Removed:   res.Removed,
		Errors:    len(res.Errors),
	})
}

func (s *Server) handleGetLUT(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	s.mu.RLock()
	entry, ok := s.byID[id]
	s.mu.RUnlock()

	if !ok {
		http.Error(w, "preset not found", http.StatusNotFound)
		return
	}

	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	switch format {
	case "", "cube":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeFile(w, r, entry.CubePath)
	case "rgba32f":
		cube, err := lut.LoadDotCube(entry.CubePath)
		if err != nil {
			http.Error(w, fmt.Sprintf("loading cached LUT: %v", err), http.StatusInternalServerError)
			return
		}
		raw, err := lut.ToRGBA32F(cube)
		if err != nil {
			http.Error(w, fmt.Sprintf("encoding rgba32f LUT: %v", err), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("X-LUT-Size", strconv.Itoa(cube.GetSize()))
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
	default:
		http.Error(w, fmt.Sprintf("unsupported format %q (expected cube or rgba32f)", format), http.StatusBadRequest)
	}
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	// Limit upload size to 64 MiB.
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		http.Error(w, fmt.Sprintf("invalid multipart form: %v", err), http.StatusBadRequest)
		return
	}

	presetID := strings.TrimSpace(r.FormValue("preset_id"))
	s.mu.RLock()
	entry, ok := s.byID[presetID]
	s.mu.RUnlock()
	if !ok {
		http.Error(w, "preset not found", http.StatusNotFound)
		return
	}

	intensity := float32(1.0)
	if rawIntensity := strings.TrimSpace(r.FormValue("intensity")); rawIntensity != "" {
		v, err := strconv.ParseFloat(rawIntensity, 32)
		if err != nil {
			http.Error(w, fmt.Sprintf("invalid intensity %q", rawIntensity), http.StatusBadRequest)
			return
		}
		intensity = float32(v)
	}

	file, header, err := r.FormFile("image")
	if err != nil {
		http.Error(w, fmt.Sprintf("missing image file: %v", err), http.StatusBadRequest)
		return
	}
	defer file.Close()

	src, _, err := image.Decode(file)
	if err != nil {
		http.Error(w, fmt.Sprintf("unsupported or invalid image: %v", err), http.StatusBadRequest)
		return
	}

	cube, err := lut.LoadDotCube(entry.CubePath)
	if err != nil {
		http.Error(w, fmt.Sprintf("loading cached LUT: %v", err), http.StatusInternalServerError)
		return
	}

	graded := lut.ApplyImage(src, cube, intensity)

	var outBuf bytes.Buffer
	if err := jpeg.Encode(&outBuf, graded, &jpeg.Options{Quality: 95}); err != nil {
		http.Error(w, fmt.Sprintf("encoding JPEG: %v", err), http.StatusInternalServerError)
		return
	}

	baseName := strings.TrimSuffix(filepath.Base(header.Filename), filepath.Ext(header.Filename))
	downloadName := sanitizeFilename(baseName+"_"+entry.Name) + ".jpg"

	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", downloadName))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(outBuf.Bytes())
}

func sanitizeFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "export"
	}
	return b.String()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
