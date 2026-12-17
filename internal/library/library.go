package library

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"loot/internal/color"
	"loot/internal/lut"
	"loot/internal/meta"
	"loot/internal/preset"
)

// DefaultDirs returns the default user-level presets and cache directories
// under the user's home directory (~/.loot/presets and ~/.loot/cache).
func DefaultDirs() (presetsDir, cacheDir string, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", fmt.Errorf("resolving user home directory: %w", err)
	}
	base := filepath.Join(home, meta.HomeDirName)
	return filepath.Join(base, meta.PresetsDirName), filepath.Join(base, meta.CacheDirName), nil
}

// SyncOptions configures how a preset library is synchronized.
type SyncOptions struct {
	PresetsDir    string
	CacheDir      string
	LUTSize       int
	EngineVersion string
}

// Entry represents a single synchronized preset ready for CLI or UI consumption.
type Entry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Format      string `json:"format"`
	RelPath     string `json:"rel_path"`
	SourcePath  string `json:"source_path"`
	CubePath    string `json:"cube_path"`
	RGBA32FPath string `json:"rgba32f_path"`
	LUTSize     int    `json:"lut_size"`
}

// FileError records a non-fatal error encountered while processing a specific preset.
type FileError struct {
	RelPath string
	Err     error
}

// SyncResult summarizes a Sync run and holds the sorted list of ready presets.
type SyncResult struct {
	Entries   []Entry
	Generated int
	Cached    int
	Removed   int
	Errors    []FileError
}

type cacheIndex struct {
	EngineVersion string                `json:"engine_version"`
	LUTSize       int                   `json:"lut_size"`
	Files         map[string]cacheEntry `json:"files"`
}

type cacheEntry struct {
	Name        string `json:"name"`
	Format      string `json:"format"`
	ModTime     int64  `json:"mod_time"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	CubeFile    string `json:"cube_file"`
	RGBA32FFile string `json:"rgba32f_file"`
	LUTSize     int    `json:"lut_size"`
}

// Sync scans opts.PresetsDir for .xmp and .cube files and ensures up-to-date .cube
// files exist in opts.CacheDir, using index.json to skip unchanged presets.
func Sync(opts SyncOptions) (*SyncResult, error) {
	if opts.PresetsDir == "" || opts.CacheDir == "" {
		return nil, fmt.Errorf("presets and cache directories must be set")
	}
	if opts.LUTSize <= 0 {
		opts.LUTSize = meta.DefaultLUTSize
	}
	if opts.EngineVersion == "" {
		opts.EngineVersion = meta.EngineVersion
	}

	if err := os.MkdirAll(opts.PresetsDir, 0o755); err != nil {
		return nil, fmt.Errorf("creating presets directory %s: %w", opts.PresetsDir, err)
	}
	if err := os.MkdirAll(opts.CacheDir, 0o755); err != nil {
		return nil, fmt.Errorf("creating cache directory %s: %w", opts.CacheDir, err)
	}

	oldIdx := loadIndex(filepath.Join(opts.CacheDir, meta.CacheIndexFilename))
	engineChanged := oldIdx.EngineVersion != opts.EngineVersion || oldIdx.LUTSize != opts.LUTSize

	newIdx := cacheIndex{
		EngineVersion: opts.EngineVersion,
		LUTSize:       opts.LUTSize,
		Files:         make(map[string]cacheEntry),
	}

	res := &SyncResult{}
	activeCubes := make(map[string]bool)
	activeRGBA := make(map[string]bool)

	// Secondary lookup by content SHA-256 so moving a preset between folders
	// reuses its cached .cube/.rgba32f instantly without recomputing the 3D LUT.
	bySHA := make(map[string]cacheEntry, len(oldIdx.Files))
	for _, prev := range oldIdx.Files {
		if prev.SHA256 != "" && prev.LUTSize >= 2 && prev.CubeFile != "" && prev.RGBA32FFile != "" {
			bySHA[prev.SHA256] = prev
		}
	}

	walkErr := filepath.WalkDir(opts.PresetsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(d.Name()))
		var format string
		switch ext {
		case ".xmp":
			format = "xmp"
		case ".cube":
			format = "cube"
		default:
			return nil
		}

		rel, err := filepath.Rel(opts.PresetsDir, path)
		if err != nil {
			res.Errors = append(res.Errors, FileError{RelPath: path, Err: err})
			return nil
		}
		rel = filepath.ToSlash(rel)

		info, err := d.Info()
		if err != nil {
			res.Errors = append(res.Errors, FileError{RelPath: rel, Err: err})
			return nil
		}

		modTime := info.ModTime().UnixNano()
		size := info.Size()
		// Engine or LUT size changes only invalidate .xmp presets; direct .cube files
		// only depend on their own bytes on disk.
		invalidated := format == "xmp" && engineChanged

		// Fast path: mod_time and size match and both cached LUT files still exist.
		if !invalidated {
			if prev, ok := oldIdx.Files[rel]; ok && prev.ModTime == modTime && prev.Size == size && prev.LUTSize >= 2 && prev.RGBA32FFile != "" {
				cubePath := filepath.Join(opts.CacheDir, prev.CubeFile)
				rgbaPath := filepath.Join(opts.CacheDir, prev.RGBA32FFile)
				if fileExists(cubePath) && fileExists(rgbaPath) {
					if prev.Format == "" {
						prev.Format = format
					}
					newIdx.Files[rel] = prev
					activeCubes[prev.CubeFile] = true
					activeRGBA[prev.RGBA32FFile] = true
					res.Cached++
					res.Entries = append(res.Entries, buildEntry(rel, path, cubePath, rgbaPath, prev))
					return nil
				}
			}
		}

		// Read file and compute content hash.
		data, err := os.ReadFile(path)
		if err != nil {
			res.Errors = append(res.Errors, FileError{RelPath: rel, Err: err})
			return nil
		}
		sum := sha256Hex(data)

		// Content-hash fast path: file was touched, copied, or moved between folders
		// with identical bytes -> reuse existing cached .cube and .rgba32f instantly.
		if !invalidated {
			prev, ok := oldIdx.Files[rel]
			if !ok || prev.SHA256 != sum {
				prev, ok = bySHA[sum]
			}
			if ok && prev.SHA256 == sum && prev.LUTSize >= 2 && prev.RGBA32FFile != "" {
				cubePath := filepath.Join(opts.CacheDir, prev.CubeFile)
				rgbaPath := filepath.Join(opts.CacheDir, prev.RGBA32FFile)
				if fileExists(cubePath) && fileExists(rgbaPath) {
					if prev.Format == "" {
						prev.Format = format
					}
					prev.ModTime = modTime
					prev.Size = size
					newIdx.Files[rel] = prev
					activeCubes[prev.CubeFile] = true
					activeRGBA[prev.RGBA32FFile] = true
					res.Cached++
					res.Entries = append(res.Entries, buildEntry(rel, path, cubePath, rgbaPath, prev))
					return nil
				}
			}
		}

		// Cache miss: parse source file and write normalized .cube and .rgba32f to cache.
		var (
			name string
			c    *lut.Cube
		)
		if format == "cube" {
			var title string
			c, title, err = lut.ParseDotCubeWithTitle(strings.NewReader(string(data)))
			if err != nil {
				res.Errors = append(res.Errors, FileError{RelPath: rel, Err: err})
				return nil
			}
			name = title
		} else {
			p, parseErr := preset.ParseXMP(strings.NewReader(string(data)))
			if parseErr != nil {
				res.Errors = append(res.Errors, FileError{RelPath: rel, Err: parseErr})
				return nil
			}
			name = p.Name
			c = lut.Generate(opts.LUTSize, color.BuildPipeline(p))
		}

		if name == "" {
			name = strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
		}

		id := cacheID(rel, sum)
		cubeFile := id + ".cube"
		rgbaFile := id + ".rgba32f"
		cubePath := filepath.Join(opts.CacheDir, cubeFile)
		rgbaPath := filepath.Join(opts.CacheDir, rgbaFile)

		content := lut.ToDotCube(c, name)
		if err := os.WriteFile(cubePath, []byte(content), 0o644); err != nil {
			res.Errors = append(res.Errors, FileError{RelPath: rel, Err: err})
			return nil
		}

		rawRGBA, err := lut.ToRGBA32F(c)
		if err != nil {
			res.Errors = append(res.Errors, FileError{RelPath: rel, Err: err})
			return nil
		}
		if err := os.WriteFile(rgbaPath, rawRGBA, 0o644); err != nil {
			res.Errors = append(res.Errors, FileError{RelPath: rel, Err: err})
			return nil
		}

		entry := cacheEntry{
			Name:        name,
			Format:      format,
			ModTime:     modTime,
			Size:        size,
			SHA256:      sum,
			CubeFile:    cubeFile,
			RGBA32FFile: rgbaFile,
			LUTSize:     c.GetSize(),
		}
		newIdx.Files[rel] = entry
		activeCubes[cubeFile] = true
		activeRGBA[rgbaFile] = true
		res.Generated++
		res.Entries = append(res.Entries, buildEntry(rel, path, cubePath, rgbaPath, entry))
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("scanning presets directory %s: %w", opts.PresetsDir, walkErr)
	}

	// Clean up obsolete .cube and .rgba32f files from deleted or updated presets.
	for rel, prev := range oldIdx.Files {
		if _, stillPresent := newIdx.Files[rel]; !stillPresent {
			res.Removed++
		}
		if prev.CubeFile != "" && !activeCubes[prev.CubeFile] {
			_ = os.Remove(filepath.Join(opts.CacheDir, prev.CubeFile))
		}
		if prev.RGBA32FFile != "" && !activeRGBA[prev.RGBA32FFile] {
			_ = os.Remove(filepath.Join(opts.CacheDir, prev.RGBA32FFile))
		}
	}

	if err := saveIndex(filepath.Join(opts.CacheDir, meta.CacheIndexFilename), newIdx); err != nil {
		return nil, fmt.Errorf("saving cache index: %w", err)
	}

	sort.Slice(res.Entries, func(i, j int) bool {
		li := strings.ToLower(res.Entries[i].Name)
		lj := strings.ToLower(res.Entries[j].Name)
		if li != lj {
			return li < lj
		}
		return res.Entries[i].RelPath < res.Entries[j].RelPath
	})

	return res, nil
}

func buildEntry(rel, sourcePath, cubePath, rgbaPath string, c cacheEntry) Entry {
	return Entry{
		ID:          strings.TrimSuffix(c.CubeFile, ".cube"),
		Name:        c.Name,
		Format:      c.Format,
		RelPath:     rel,
		SourcePath:  sourcePath,
		CubePath:    cubePath,
		RGBA32FPath: rgbaPath,
		LUTSize:     c.LUTSize,
	}
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func cacheID(relPath, contentHash string) string {
	h := sha256.Sum256([]byte(relPath + "\x00" + contentHash))
	return hex.EncodeToString(h[:8])
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func loadIndex(path string) cacheIndex {
	empty := cacheIndex{Files: make(map[string]cacheEntry)}

	data, err := os.ReadFile(path)
	if err != nil {
		return empty
	}
	var idx cacheIndex
	if err := json.Unmarshal(data, &idx); err != nil {
		return empty
	}
	if idx.Files == nil {
		idx.Files = make(map[string]cacheEntry)
	}
	return idx
}

func saveIndex(path string, idx cacheIndex) error {
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil && !errors.Is(err, os.ErrNotExist) {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
