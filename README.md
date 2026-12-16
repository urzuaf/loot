# `hpa` — Humble Preset Applicator

Lightweight, **zero-dependency** Go CLI and local two-panel WebGL2 previewer for applying Adobe Lightroom `.xmp` presets and `.cube` 3D LUTs directly to photos.

> **Not a full photo editor:** `hpa` is built for a fast, focused workflow — *drop a folder of `.xmp` / `.cube` presets + open a photo → browse styles with arrow keys → export a single photo or batch-process an entire folder*.

## Features

- **Zero external dependencies:** pure Go 1.22+ standard library — no `ffmpeg`, no Node, no runtime dependencies.
- **Full `.xmp` → 3D LUT color engine** ($33 \times 33 \times 33$, linear RGB + sRGB IEC 61966-2-1 pipeline):
  - **White Balance:** relative (`IncrementalTemperature`, `IncrementalTint`) and absolute Kelvin (`Temperature`, `Tint`)
  - **Tone:** `Exposure2012`, `Contrast2012`, `Highlights2012`, `Shadows2012`, `Whites2012`, `Blacks2012`, plus $C^1$-continuous soft highlight roll-off
  - **Curves:** 4-zone Parametric Curve (`ParametricShadows/Darks/Lights/Highlights`), master `ToneCurvePV2012`, and per-channel RGB curves (`Red`, `Green`, `Blue`) via Fritsch-Carlson monotonic cubic splines
  - **Color & HSL:** `Vibrance`, `Saturation`, 8-band HSL mixer (`Hue`, `Saturation`, `Luminance`), `PointColors`, and Black & White mode (`ConvertToGrayscale` + 8-band `GrayMixer`)
  - **Color Grading / Split Toning:** Shadows, Midtones, Highlights, and Global wheels (`Hue`, `Saturation`, `Luminance`, `Balance`, `Blending`)
  - **Camera Calibration:** `ShadowTint` and row-normalized 3×3 primary `Hue` / `Saturation` matrix
- **Multi-format preset library (`hpa sync` / `hpa list`):** scans `.xmp` and `.cube` files recursively with `index.json` caching (`mod_time`, `size`, `sha256`, and selective `engine_version` invalidation).
- **Native Go batch export (`hpa apply`):** parallel trilinear 3D LUT application on JPEG/PNG (single photo or recursive directory), with `-intensity`, `-quality`, `-workers`, and cascading preset lookup (direct file, relative path, or friendly name).
- **GPU-ready binary `rgba32f` format:** export and serve raw IEEE 754 little-endian `RGBA32F` cubes (`16 * N³` bytes) via `hpa convert -format rgba32f` and `GET /api/lut/{id}?format=rgba32f`.
- **Real-time two-panel UI (`hpa ui`):** embedded single-binary HTTP server (`go:embed`) with WebGL2 `TEXTURE_3D` GPU preview, `↑`/`↓` navigation, hold `Space` for Before/After, and native JPEG export.

## Requirements

- **Go 1.22+**

## Usage

### 1. Preview presets in real time (`hpa ui`)
Place your `.xmp` or `.cube` files in `~/.hpa/presets/` (subfolders supported) and run:

```sh
go run ./cmd/hpa ui
```

Open `http://127.0.0.1:8080`, drag & drop a photo, and use:
- `↑` / `↓` to switch presets instantaneously on GPU
- Hold `Space` to compare Original vs. Preset
- **Sync** to pick up newly added presets without restarting
- **Export** to save the graded JPEG natively

Custom directories or address:

```sh
go run ./cmd/hpa ui -presets ./my-presets -cache ./my-cache -addr 127.0.0.1:8080
```

### 2. Apply a preset to one photo or an entire folder (`hpa apply`)

```sh
# Single photo (using a preset name, relative path, or direct .xmp/.cube file)
go run ./cmd/hpa apply -preset film/warm -in photo.jpg -out graded.jpg

# Batch-process an entire folder recursively in parallel (preserving subfolders)
go run ./cmd/hpa apply -preset "Warm Sunset" -in ./trip-photos/ -out ./trip-graded/ -intensity 0.85 -quality 95
```

### 3. List and sync your preset library (`hpa list` / `hpa sync`)

```sh
go run ./cmd/hpa list
go run ./cmd/hpa sync
```

### 4. Convert a single `.xmp` to `.cube` or binary `.rgba32f` (`hpa convert`)

```sh
go run ./cmd/hpa convert -xmp preset.xmp -out output.cube
go run ./cmd/hpa convert -xmp preset.xmp -format rgba32f -out output.rgba32f
```

## Development & Tests

```sh
go test -race ./...
go test -bench=. -benchmem ./internal/lut
```
