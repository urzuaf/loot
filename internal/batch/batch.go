package batch

import (
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"loot/internal/lut"
)

// Options configures single-file or directory batch LUT application.
type Options struct {
	InputPath  string
	OutputPath string
	Cube       *lut.Cube
	PresetName string
	Intensity  float32 // [0, 1]
	Quality    int     // JPEG quality 1..100 (default 95)
	Workers    int     // <= 0 defaults to runtime.NumCPU()
}

// FileError records a non-fatal error for a single image in a batch.
type FileError struct {
	InputPath string
	Err       error
}

// Result summarizes an Apply run.
type Result struct {
	Processed int
	Skipped   int
	Errors    []FileError
	Outputs   []string
}

type job struct {
	inPath  string
	outPath string
}

// Apply grades a single image file or all supported images inside a directory recursively.
func Apply(opts Options) (*Result, error) {
	if opts.InputPath == "" {
		return nil, fmt.Errorf("input path must be set")
	}
	if opts.Cube == nil {
		return nil, fmt.Errorf("LUT cube must not be nil")
	}
	if opts.Quality <= 0 {
		opts.Quality = 95
	} else if opts.Quality > 100 {
		opts.Quality = 100
	}

	info, err := os.Stat(opts.InputPath)
	if err != nil {
		return nil, fmt.Errorf("stat input %s: %w", opts.InputPath, err)
	}

	if !info.IsDir() {
		return applySingle(opts)
	}
	return applyDirectory(opts)
}

func applySingle(opts Options) (*Result, error) {
	if !isSupportedImage(opts.InputPath) {
		return nil, fmt.Errorf("unsupported image format %q (expected .jpg, .jpeg, or .png)", filepath.Ext(opts.InputPath))
	}

	outPath := resolveSingleOutputPath(opts.InputPath, opts.OutputPath, opts.PresetName)
	same, err := samePath(opts.InputPath, outPath)
	if err != nil {
		return nil, err
	}
	if same {
		return nil, fmt.Errorf("output path %s must not overwrite input file", outPath)
	}

	if err := processFile(opts.InputPath, outPath, opts.Cube, opts.Intensity, opts.Quality); err != nil {
		return nil, err
	}

	return &Result{
		Processed: 1,
		Outputs:   []string{outPath},
	}, nil
}

func applyDirectory(opts Options) (*Result, error) {
	if strings.TrimSpace(opts.OutputPath) == "" {
		return nil, fmt.Errorf("output directory is required when input is a directory")
	}
	same, err := samePath(opts.InputPath, opts.OutputPath)
	if err != nil {
		return nil, err
	}
	if same {
		return nil, fmt.Errorf("output directory must be different from input directory")
	}

	absOut, err := filepath.Abs(opts.OutputPath)
	if err != nil {
		return nil, fmt.Errorf("resolving output directory: %w", err)
	}

	var (
		jobs    []job
		skipped int
	)

	walkErr := filepath.WalkDir(opts.InputPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if absCur, absErr := filepath.Abs(path); absErr == nil && absCur == absOut {
				return filepath.SkipDir
			}
			return nil
		}
		if !isSupportedImage(path) {
			skipped++
			return nil
		}

		rel, err := filepath.Rel(opts.InputPath, path)
		if err != nil {
			return err
		}
		jobs = append(jobs, job{
			inPath:  path,
			outPath: filepath.Join(opts.OutputPath, rel),
		})
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("scanning input directory %s: %w", opts.InputPath, walkErr)
	}

	res := &Result{Skipped: skipped}
	if len(jobs) == 0 {
		return res, nil
	}

	workers := opts.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	if workers > len(jobs) {
		workers = len(jobs)
	}
	if workers < 1 {
		workers = 1
	}

	jobCh := make(chan job, len(jobs))
	for _, j := range jobs {
		jobCh <- j
	}
	close(jobCh)

	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	wg.Add(workers)

	for range workers {
		go func() {
			defer wg.Done()
			for j := range jobCh {
				err := processFile(j.inPath, j.outPath, opts.Cube, opts.Intensity, opts.Quality)
				mu.Lock()
				if err != nil {
					res.Errors = append(res.Errors, FileError{InputPath: j.inPath, Err: err})
				} else {
					res.Processed++
					res.Outputs = append(res.Outputs, j.outPath)
				}
				mu.Unlock()
			}
		}()
	}

	wg.Wait()
	sort.Strings(res.Outputs)
	return res, nil
}

func processFile(inPath, outPath string, cube *lut.Cube, intensity float32, quality int) error {
	f, err := os.Open(inPath)
	if err != nil {
		return fmt.Errorf("opening %s: %w", inPath, err)
	}
	src, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		return fmt.Errorf("decoding %s: %w", inPath, err)
	}

	graded := lut.ApplyImage(src, cube, intensity)

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return fmt.Errorf("creating output directory for %s: %w", outPath, err)
	}

	outFile, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("creating %s: %w", outPath, err)
	}

	var encErr error
	if strings.EqualFold(filepath.Ext(outPath), ".png") {
		encErr = png.Encode(outFile, graded)
	} else {
		encErr = jpeg.Encode(outFile, graded, &jpeg.Options{Quality: quality})
	}
	closeErr := outFile.Close()
	if encErr != nil {
		_ = os.Remove(outPath)
		return fmt.Errorf("encoding %s: %w", outPath, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("closing %s: %w", outPath, closeErr)
	}
	return nil
}

func resolveSingleOutputPath(inPath, outPath, presetName string) string {
	ext := filepath.Ext(inPath)
	base := strings.TrimSuffix(filepath.Base(inPath), ext)

	if strings.TrimSpace(outPath) == "" {
		suffix := sanitizeSlug(presetName)
		if suffix == "" {
			suffix = "graded"
		}
		return filepath.Join(filepath.Dir(inPath), base+"_"+suffix+ext)
	}

	if info, err := os.Stat(outPath); err == nil && info.IsDir() {
		return filepath.Join(outPath, filepath.Base(inPath))
	}
	if !isSupportedImage(outPath) {
		return filepath.Join(outPath, filepath.Base(inPath))
	}
	return outPath
}

func isSupportedImage(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png":
		return true
	default:
		return false
	}
}

func samePath(a, b string) (bool, error) {
	absA, err := filepath.Abs(a)
	if err != nil {
		return false, err
	}
	absB, err := filepath.Abs(b)
	if err != nil {
		return false, err
	}
	return filepath.Clean(absA) == filepath.Clean(absB), nil
}

func sanitizeSlug(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteRune('_')
		}
	}
	return b.String()
}
