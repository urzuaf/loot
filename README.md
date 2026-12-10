# `hpa` — Humble Preset Applicator

Lightweight, zero-dependency Go CLI and local two-panel WebGL2 previewer for applying Adobe Lightroom `.xmp` presets via 3D LUTs (`.cube`).

> **Not a full photo editor:** `hpa` is built for a simple workflow — *drop a folder of `.xmp` presets + open a photo → browse styles with arrow keys → export*.

## Features (`v0.1`)

- **`.xmp` → `.cube` 3D LUT engine** ($33 \times 33 \times 33$, linear RGB + sRGB IEC 61966-2-1 pipeline):
  - White Balance (`IncrementalTemperature`, `IncrementalTint`)
  - Tone (`Exposure2012`, `Contrast2012`, `Highlights2012`, `Shadows2012`, `Whites2012`, `Blacks2012`)
  - Master Tone Curve (`ToneCurvePV2012` via Fritsch-Carlson monotonic cubic spline)
  - Color (`Vibrance`, `Saturation`)
- **Automatic preset library sync (`hpa sync`):** recursively scans `.xmp` files and caches `.cube` outputs with `index.json` (`mod_time`, `size`, `sha256`, and `engine_version` invalidation).
- **Real-time two-panel UI (`hpa ui`):** embedded single-binary HTTP server (`go:embed`) with WebGL2 `TEXTURE_3D` GPU preview, `↑`/`↓` preset navigation, hold `Space` for Before/After, and `ffmpeg`-powered JPEG export.

## Requirements

- **Go 1.22+**
- **`ffmpeg`** in `PATH` (used for final JPEG export in `v0.1`; native Go export is planned for a future release)

## Usage

### 1. Start the preview UI
Put your `.xmp` presets into `~/.hpa/presets/` (subfolders supported) and run:

```sh
go run ./cmd/hpa ui
```

Then open `http://127.0.0.1:8080` in your browser, drag & drop a photo, and use:
- `↑` / `↓` to switch presets in real time
- Hold `Space` to compare Original vs. Preset
- **Sync** to pick up newly added `.xmp` files without restarting
- **Export** to save the graded JPEG

You can override the default folders or listen address:

```sh
go run ./cmd/hpa ui -presets ./my-presets -cache ./my-cache -addr 127.0.0.1:8080
```

### 2. Sync a folder of `.xmp` presets to `.cube`

```sh
go run ./cmd/hpa sync
# or with custom folders:
go run ./cmd/hpa sync -presets ./my-presets -cache ./my-cache
```

### 3. Convert a single `.xmp` file

```sh
go run ./cmd/hpa convert -xmp path/to/preset.xmp -out output.cube
```

## Development & Tests

```sh
go test ./...
```

## Planned Next Steps

- Full color engine: RGB channel curves, 8-channel HSL mixer, Split Toning / Color Grading, and primary calibration.
- Native Go 3D LUT application (trilinear interpolation) to export without `ffmpeg`.
- Batch CLI mode (`hpa apply`) with parallel processing and UI intensity slider.
- Binary `rgba32f` LUT export and direct `.cube` input support.
