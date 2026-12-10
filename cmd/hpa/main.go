package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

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
	fmt.Fprintln(os.Stderr, "  sync     Sync a folder of .xmp presets into cached .cube files")
	fmt.Fprintln(os.Stderr, "  convert  Convert a single .xmp file into a .cube file")
	fmt.Fprintln(os.Stderr, "  demo     Generate identity and inverse test .cube files")
}

func runUI(args []string) error {
	defaultPresets, defaultCache, err := library.DefaultDirs()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("ui", flag.ExitOnError)
	presetsDir := fs.String("presets", defaultPresets, "directory containing .xmp presets")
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

func runSync(args []string) error {
	defaultPresets, defaultCache, err := library.DefaultDirs()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("sync", flag.ExitOnError)
	presetsDir := fs.String("presets", defaultPresets, "directory containing .xmp presets")
	cacheDir := fs.String("cache", defaultCache, "directory for cached .cube files and index.json")
	lutSize := fs.Int("size", meta.DefaultLUTSize, "3D LUT cube size")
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

func runConvert(args []string) error {
	fs := flag.NewFlagSet("convert", flag.ExitOnError)
	xmpPath := fs.String("xmp", "", "path to an input .xmp preset file")
	outPath := fs.String("out", "", "output .cube file path (defaults to cubes/<name>.cube)")
	lutSize := fs.Int("size", meta.DefaultLUTSize, "3D LUT cube size")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *xmpPath == "" {
		return fmt.Errorf("missing required -xmp flag")
	}

	p, err := preset.LoadXMP(*xmpPath)
	if err != nil {
		return err
	}

	out := *outPath
	if out == "" {
		base := strings.TrimSuffix(filepath.Base(*xmpPath), filepath.Ext(*xmpPath))
		out = filepath.Join("cubes", base+".cube")
	}

	title := p.Name
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(*xmpPath), filepath.Ext(*xmpPath))
	}

	cube := lut.Generate(*lutSize, color.BuildPipeline(p))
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
