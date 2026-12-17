package library

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"loot/internal/color"
	"loot/internal/lut"
	"loot/internal/meta"
	"loot/internal/preset"
)

// ResolvedPreset holds a ready-to-apply 3D LUT resolved from a file path or library entry.
type ResolvedPreset struct {
	Name   string
	Source string
	Cube   *lut.Cube
}

// ResolvePreset locates a preset using a cascading lookup:
//  1. Direct file path on disk (.xmp or .cube).
//  2. Exact relative path inside the synced library (with or without .xmp).
//  3. Case-insensitive friendly Name or base filename without extension (must be unique).
func ResolvePreset(ref string, opts SyncOptions) (*ResolvedPreset, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, fmt.Errorf("preset reference must not be empty")
	}

	lutSize := opts.LUTSize
	if lutSize <= 0 {
		lutSize = meta.DefaultLUTSize
	}

	// 1. Direct file on disk.
	if fileExists(ref) {
		ext := strings.ToLower(filepath.Ext(ref))
		base := strings.TrimSuffix(filepath.Base(ref), filepath.Ext(ref))
		switch ext {
		case ".cube":
			c, err := lut.LoadDotCube(ref)
			if err != nil {
				return nil, err
			}
			return &ResolvedPreset{Name: base, Source: ref, Cube: c}, nil
		case ".xmp":
			p, err := preset.LoadXMP(ref)
			if err != nil {
				return nil, err
			}
			name := p.Name
			if name == "" {
				name = base
			}
			c := lut.Generate(lutSize, color.BuildPipeline(p))
			return &ResolvedPreset{Name: name, Source: ref, Cube: c}, nil
		default:
			return nil, fmt.Errorf("unsupported preset format %q (expected .xmp or .cube)", ext)
		}
	}

	// 2 & 3. Search synced library.
	res, err := Sync(opts)
	if err != nil {
		return nil, err
	}

	normRef := strings.ToLower(filepath.ToSlash(ref))

	// Exact relative path match (with extension) is always unambiguous.
	var relNoExtMatches []Entry
	for _, e := range res.Entries {
		relLower := strings.ToLower(e.RelPath)
		if normRef == relLower {
			return loadResolvedEntry(e)
		}
		relNoExt := strings.TrimSuffix(relLower, path.Ext(relLower))
		if normRef == relNoExt {
			relNoExtMatches = append(relNoExtMatches, e)
		}
	}
	if len(relNoExtMatches) == 1 {
		return loadResolvedEntry(relNoExtMatches[0])
	}
	if len(relNoExtMatches) > 1 {
		return nil, ambiguousPresetError(ref, relNoExtMatches)
	}

	// Case-insensitive match by friendly Name or base filename without extension.
	var matches []Entry
	for _, e := range res.Entries {
		nameLower := strings.ToLower(e.Name)
		base := path.Base(e.RelPath)
		baseNoExt := strings.ToLower(strings.TrimSuffix(base, path.Ext(base)))
		if normRef == nameLower || normRef == baseNoExt {
			matches = append(matches, e)
		}
	}

	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("preset %q not found", ref)
	case 1:
		return loadResolvedEntry(matches[0])
	default:
		return nil, ambiguousPresetError(ref, matches)
	}
}

func ambiguousPresetError(ref string, matches []Entry) error {
	paths := make([]string, len(matches))
	for i, m := range matches {
		paths[i] = m.RelPath
	}
	return fmt.Errorf("ambiguous preset %q: matches %s", ref, strings.Join(paths, ", "))
}

func loadResolvedEntry(e Entry) (*ResolvedPreset, error) {
	c, err := lut.LoadDotCube(e.CubePath)
	if err != nil {
		return nil, err
	}
	return &ResolvedPreset{
		Name:   e.Name,
		Source: e.RelPath,
		Cube:   c,
	}, nil
}
