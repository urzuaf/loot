package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"hpa/internal/batch"
	"hpa/internal/color"
	"hpa/internal/library"
	"hpa/internal/lut"
	"hpa/internal/meta"
	"hpa/internal/preset"
	"hpa/internal/ui"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	var err error
	switch os.Args[1] {
	case "ui":
		err = runUI(os.Args[2:])
	case "apply":
		err = runApply(os.Args[2:])
	case "list":
		err = runList(os.Args[2:])
	case "sync":
		err = runSync(os.Args[2:])
	case "convert":
		err = runConvert(os.Args[2:])
	case "demo":
		err = runDemo(os.Args[2:])
	case "-h", "--help", "help":
		printUsage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, "%s %s — Humble Preset Applicator\n", meta.AppName, meta.AppVersion)
	fmt.Fprintf(os.Stderr, "Usage: %s <command> [flags]\n\n", meta.AppName)
	fmt.Fprintln(os.Stderr, "Commands:")
	fmt.Fprintln(os.Stderr, "  ui       Start the local two-panel real-time preview UI")
	fmt.Fprintln(os.Stderr, "  apply    Apply a preset (.xmp/.cube/name) to a photo or folder")
	fmt.Fprintln(os.Stderr, "  list     List synced presets with short names for CLI usage")
	fmt.Fprintln(os.Stderr, "  sync     Sync a folder of .xmp and .cube presets into cached .cube files")
	fmt.Fprintln(os.Stderr, "  convert  Convert a single .xmp file into a .cube or .rgba32f LUT")
	fmt.Fprintln(os.Stderr, "  demo     Generate identity and inverse test .cube files")
}

func runUI(args []string) error {
	defaultPresets, defaultCache, err := library.DefaultDirs()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("ui", flag.ExitOnError)
	presetsDir := fs.String("presets", defaultPresets, "directory containing .xmp and .cube presets")
	cacheDir := fs.String("cache", defaultCache, "directory for cached .cube files and index.json")
	addr := fs.String("addr", meta.DefaultUIAddr, "local address to listen on")
	lutSize := fs.Int("size", meta.DefaultLUTSize, "3D LUT cube size")
	if err := fs.Parse(args); err != nil {
		return err
	}

	srv, res, err := ui.NewServer(library.SyncOptions{
		PresetsDir: *presetsDir,
		CacheDir:   *cacheDir,
		LUTSize:    *lutSize,
	})
	if err != nil {
		return err
	}

	handler, err := srv.Handler()
	if err != nil {
		return err
	}

	fmt.Printf("%s %s (engine %s)\n", meta.AppName, meta.AppVersion, meta.EngineVersion)
	fmt.Printf("Presets: %s (%d ready: %d generated, %d cached)\n",
		*presetsDir, len(res.Entries), res.Generated, res.Cached)
	fmt.Printf("Open http://%s in your browser (Ctrl+C to stop)\n", *addr)

	return http.ListenAndServe(*addr, handler)
}

func runApply(args []string) error {
	defaultPresets, defaultCache, err := library.DefaultDirs()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("apply", flag.ExitOnError)
	presetRef := fs.String("preset", "", "preset file (.xmp/.cube), relative path, or name")
	inPath := fs.String("in", "", "input photo file or directory")
	outPath := fs.String("out", "", "output file or directory (required for directory input)")
	intensity := fs.Float64("intensity", 1.0, "LUT blend intensity in [0.0, 1.0]")
	quality := fs.Int("quality", 95, "JPEG output quality (1-100)")
	workers := fs.Int("workers", 0, "number of parallel workers (0 = auto)")
	presetsDir := fs.String("presets", defaultPresets, "directory containing .xmp and .cube presets")
	cacheDir := fs.String("cache", defaultCache, "directory for cached .cube files and index.json")
	lutSize := fs.Int("size", meta.DefaultLUTSize, "3D LUT cube size")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *presetRef == "" {
		return fmt.Errorf("missing required -preset flag")
	}
	if *inPath == "" {
		return fmt.Errorf("missing required -in flag")
	}

	resolved, err := library.ResolvePreset(*presetRef, library.SyncOptions{
		PresetsDir: *presetsDir,
		CacheDir:   *cacheDir,
		LUTSize:    *lutSize,
	})
	if err != nil {
		return err
	}

	start := time.Now()
	res, err := batch.Apply(batch.Options{
		InputPath:  *inPath,
		OutputPath: *outPath,
		Cube:       resolved.Cube,
		PresetName: resolved.Name,
		Intensity:  float32(*intensity),
		Quality:    *quality,
		Workers:    *workers,
	})
	if err != nil {
		return err
	}

	elapsed := time.Since(start).Round(time.Millisecond)
	fmt.Printf("Applied %q to %d image(s) in %s", resolved.Name, res.Processed, elapsed)
	if res.Skipped > 0 {
		fmt.Printf(" (%d skipped)", res.Skipped)
	}
	fmt.Println()
	if len(res.Outputs) == 1 {
		fmt.Printf("  -> %s\n", res.Outputs[0])
	}
	for _, fe := range res.Errors {
		fmt.Fprintf(os.Stderr, "  ! failed %s: %v\n", fe.InputPath, fe.Err)
	}
	if len(res.Errors) > 0 {
		return fmt.Errorf("%d image(s) failed to process", len(res.Errors))
	}
	return nil
}

func runList(args []string) error {
	defaultPresets, defaultCache, err := library.DefaultDirs()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("list", flag.ExitOnError)
	presetsDir := fs.String("presets", defaultPresets, "directory containing .xmp and .cube presets")
	cacheDir := fs.String("cache", defaultCache, "directory for cached .cube files and index.json")
	lutSize := fs.Int("size", meta.DefaultLUTSize, "3D LUT cube size")
	asJSON := fs.Bool("json", false, "output synced library as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	res, err := library.Sync(library.SyncOptions{
		PresetsDir: *presetsDir,
		CacheDir:   *cacheDir,
		LUTSize:    *lutSize,
	})
	if err != nil {
		return err
	}

	if *asJSON {
		return writeSyncJSON(*presetsDir, *cacheDir, res)
	}

	if len(res.Entries) == 0 {
		fmt.Printf("No presets found in %s\n", *presetsDir)
		return nil
	}
	for _, e := range res.Entries {
		shortRef := strings.TrimSuffix(e.RelPath, path.Ext(e.RelPath))
		fmt.Printf("%-45s  %s\n", shortRef, e.Name)
	}
	return nil
}

func runSync(args []string) error {
	defaultPresets, defaultCache, err := library.DefaultDirs()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("sync", flag.ExitOnError)
	presetsDir := fs.String("presets", defaultPresets, "directory containing .xmp and .cube presets")
	cacheDir := fs.String("cache", defaultCache, "directory for cached .cube files and index.json")
	lutSize := fs.Int("size", meta.DefaultLUTSize, "3D LUT cube size")
	asJSON := fs.Bool("json", false, "output synced library as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	res, err := library.Sync(library.SyncOptions{
		PresetsDir: *presetsDir,
		CacheDir:   *cacheDir,
		LUTSize:    *lutSize,
	})
	if err != nil {
		return err
	}

	if *asJSON {
		return writeSyncJSON(*presetsDir, *cacheDir, res)
	}

	fmt.Printf("Sync complete (engine %s): %d generated, %d cached, %d removed (%d total)\n",
		meta.EngineVersion, res.Generated, res.Cached, res.Removed, len(res.Entries))
	for _, e := range res.Entries {
		fmt.Printf("  - %s (%s)\n", e.Name, e.RelPath)
	}
	for _, fe := range res.Errors {
		fmt.Fprintf(os.Stderr, "  ! skipped %s: %v\n", fe.RelPath, fe.Err)
	}
	return nil
}

type syncErrorDTO struct {
	RelPath string `json:"rel_path"`
	Error   string `json:"error"`
}

type syncJSONPayload struct {
	AppVersion    string          `json:"app_version"`
	EngineVersion string          `json:"engine_version"`
	PresetsDir    string          `json:"presets_dir"`
	CacheDir      string          `json:"cache_dir"`
	Generated     int             `json:"generated"`
	Cached        int             `json:"cached"`
	Removed       int             `json:"removed"`
	Errors        []syncErrorDTO  `json:"errors"`
	Entries       []library.Entry `json:"entries"`
}

func writeSyncJSON(presetsDir, cacheDir string, res *library.SyncResult) error {
	errs := make([]syncErrorDTO, len(res.Errors))
	for i, fe := range res.Errors {
		errs[i] = syncErrorDTO{RelPath: fe.RelPath, Error: fe.Err.Error()}
	}
	entries := res.Entries
	if entries == nil {
		entries = []library.Entry{}
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(syncJSONPayload{
		AppVersion:    meta.AppVersion,
		EngineVersion: meta.EngineVersion,
		PresetsDir:    presetsDir,
		CacheDir:      cacheDir,
		Generated:     res.Generated,
		Cached:        res.Cached,
		Removed:       res.Removed,
		Errors:        errs,
		Entries:       entries,
	})
}

func runConvert(args []string) error {
	fs := flag.NewFlagSet("convert", flag.ExitOnError)
	xmpPath := fs.String("xmp", "", "path to an input .xmp preset file")
	outPath := fs.String("out", "", "output file path (defaults to cubes/<name>.<format>)")
	format := fs.String("format", "cube", "output LUT format: cube or rgba32f")
	lutSize := fs.Int("size", meta.DefaultLUTSize, "3D LUT cube size")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *xmpPath == "" {
		return fmt.Errorf("missing required -xmp flag")
	}

	fmtLower := strings.ToLower(strings.TrimSpace(*format))
	if fmtLower != "cube" && fmtLower != "rgba32f" {
		return fmt.Errorf("unsupported format %q (expected cube or rgba32f)", *format)
	}

	p, err := preset.LoadXMP(*xmpPath)
	if err != nil {
		return err
	}

	out := *outPath
	if out == "" {
		base := strings.TrimSuffix(filepath.Base(*xmpPath), filepath.Ext(*xmpPath))
		out = filepath.Join("cubes", base+"."+fmtLower)
	}

	title := p.Name
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(*xmpPath), filepath.Ext(*xmpPath))
	}

	cube := lut.Generate(*lutSize, color.BuildPipeline(p))
	if fmtLower == "rgba32f" {
		return writeRGBA32F(out, cube)
	}
	return writeCube(out, title, cube)
}

func runDemo(args []string) error {
	fs := flag.NewFlagSet("demo", flag.ExitOnError)
	lutSize := fs.Int("size", meta.DefaultLUTSize, "3D LUT cube size")
	if err := fs.Parse(args); err != nil {
		return err
	}

	demos := []struct {
		file  string
		title string
		cube  *lut.Cube
	}{
		{file: "identity.cube", title: "Identity", cube: lut.NewIdentity(*lutSize)},
		{file: "inverse.cube", title: "Inverse", cube: lut.Generate(*lutSize, color.Inverse)},
	}

	for _, d := range demos {
		if err := writeCube(filepath.Join("cubes", d.file), d.title, d.cube); err != nil {
			return err
		}
	}
	return nil
}

func writeCube(outPath, title string, cube *lut.Cube) error {
	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating directory %s: %w", dir, err)
	}

	content := lut.ToDotCube(cube, title)
	if err := os.WriteFile(outPath, []byte(content), 0o644); err != nil {
		return fmt.Errorf("writing file %s: %w", outPath, err)
	}

	fmt.Printf("LUT generated at %s (%d^3 points)\n", outPath, cube.GetSize())
	return nil
}

func writeRGBA32F(outPath string, cube *lut.Cube) error {
	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating directory %s: %w", dir, err)
	}

	raw, err := lut.ToRGBA32F(cube)
	if err != nil {
		return err
	}
	if err := os.WriteFile(outPath, raw, 0o644); err != nil {
		return fmt.Errorf("writing file %s: %w", outPath, err)
	}

	fmt.Printf("Binary RGBA32F LUT generated at %s (%d^3 points, %d bytes)\n", outPath, cube.GetSize(), len(raw))
	return nil
}
