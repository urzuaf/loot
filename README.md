# `loot` — Native macOS Preset & 3D LUT Engine

Fast, **zero-dependency** Go 3D LUT color engine and native **macOS SwiftUI + CoreImage (Metal)** desktop app for managing and applying Adobe Lightroom `.xmp` presets and `.cube` 3D LUTs directly to photos.

> **Focused workflow:** *organize your `.xmp` / `.cube` library → drop a photo → browse looks at 120 FPS with `↑`/`↓` → compare side-by-side or hold `Space` → export a single photo or batch-process an entire folder*.

## Architecture

- **`loot` CLI (Go 1.22+ standard library):** `.xmp` / `.cube` parser, linear RGB + sRGB color pipeline, dual `.cube` / `.rgba32f` cache with SHA-256 content-addressed reuse, and parallel batch photo processor (`apply`, `sync`, `list`, `convert`). Zero external dependencies.
- **`Loot` (macOS 14+, Swift 6 + SwiftUI + CoreImage/Metal):** real-time GPU rendering via `CIColorCubeWithColorSpace`, translucent vibrancy sidebar, folder & favorites manager, keyboard-first navigation, side-by-side comparison, live intensity slider, and native JPEG/PNG/HEIC + batch export.

## Features

- **Full `.xmp` → 3D LUT color engine** ($33 \times 33 \times 33$, linear RGB + sRGB IEC 61966-2-1 pipeline):
  - **White Balance:** relative (`IncrementalTemperature`, `IncrementalTint`) and absolute Kelvin (`Temperature`, `Tint`)
  - **Tone:** `Exposure2012`, `Contrast2012`, `Highlights2012`, `Shadows2012`, `Whites2012`, `Blacks2012`, plus $C^1$-continuous soft highlight roll-off
  - **Curves:** 4-zone Parametric Curve (`ParametricShadows/Darks/Lights/Highlights`), master `ToneCurvePV2012`, and per-channel RGB curves (`Red`, `Green`, `Blue`) via Fritsch-Carlson monotonic cubic splines
  - **Color & HSL:** `Vibrance`, `Saturation`, 8-band HSL mixer (`Hue`, `Saturation`, `Luminance`), `PointColors`, and Black & White mode (`ConvertToGrayscale` + 8-band `GrayMixer`)
  - **Color Grading / Split Toning:** Shadows, Midtones, Highlights, and Global wheels (`Hue`, `Saturation`, `Luminance`, `Balance`, `Blending`)
  - **Camera Calibration:** `ShadowTint` and row-normalized 3×3 primary `Hue` / `Saturation` matrix
- **Native macOS Preset Manager:** import `.xmp`/`.cube` (`⌘I` or drag & drop), create/rename folders (`⇧⌘N`), drag presets between folders, rename presets (updating `<crs:Name>` / `TITLE`), mark favorites (`~/.loot/favorites.json`), and move items safely to macOS Trash.
- **Multi-format preset library (`loot sync` / `loot list`):** scans `.xmp` and `.cube` files recursively in `~/.loot/presets/` with `index.json` caching (`mod_time`, `size`, `sha256`, and selective `engine_version` invalidation).
- **Parallel batch export (`loot apply`):** trilinear 3D LUT application on JPEG/PNG (single photo or recursive directory), with `-intensity`, `-quality`, `-workers`, and cascading preset lookup (direct file, relative path, or friendly name).
- **GPU-ready binary `rgba32f` format:** raw IEEE 754 little-endian `RGBA32F` cubes (`16 * N³` bytes) via `loot convert -format rgba32f`.

## Requirements

- **Go 1.22+** (CLI & color engine)
- **macOS 14+** with Swift 6 / Command Line Tools (native desktop app)

## Usage

### 1. Install the `loot` CLI

```sh
go install ./cmd/loot
```

### 2. Build & Install the macOS App (`Loot.app`)

```sh
./scripts/build-macos-app.sh
open dist/Loot.app
# Or install into /Applications:
rm -rf /Applications/Loot.app && cp -R dist/Loot.app /Applications/
```

Or run directly in development mode:

```sh
swift run --package-path macos Loot
```

Shortcuts inside the app:
- `⌘O` (or drag & drop) — open a JPEG, PNG, HEIC, or TIFF photo
- `↑` / `↓` — switch presets instantaneously on Metal GPU
- Hold `Space` — compare Original vs. Preset
- `⌘\` — Side-by-Side comparison mode
- `⌘I` / `⇧⌘N` — import presets / create folder
- `⌘E` / `⇧⌘E` — export current photo / batch-export a folder
- `⌘=` / `⌘-` / `⌘0` — zoom in / zoom out / fit

### 3. Apply a preset via CLI (`loot apply`)

```sh
# Single photo (using a preset name, relative path, or direct .xmp/.cube file)
loot apply -preset film/warm -in photo.jpg -out graded.jpg

# Batch-process an entire folder recursively in parallel (preserving subfolders)
loot apply -preset "Warm Sunset" -in ./trip-photos/ -out ./trip-graded/ -intensity 0.85 -quality 95
```

### 4. List, sync, and convert presets

```sh
loot list
loot sync
loot sync -json
loot convert -xmp preset.xmp -out output.cube
loot convert -xmp preset.xmp -format rgba32f -out output.rgba32f
```

## Development & Tests

```sh
# Go engine tests & benchmarks
go test -race ./...
go test -bench=. -benchmem ./internal/lut

# Swift core & Metal GPU tests
swift run --package-path macos LootCoreTests
```
