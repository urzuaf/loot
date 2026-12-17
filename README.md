<div align="center">

<img src="macos/Resources/AppIcon.svg" width="108" height="108" alt="Loot App Icon" />

# Loot

**A fast, native macOS preset manager & 3D LUT engine for `.xmp` and `.cube` files.**

[![macOS 14+](https://img.shields.io/badge/macOS-14%2B-000000?style=flat&logo=apple&logoColor=white)](https://www.apple.com/macos/)
[![Swift 6](https://img.shields.io/badge/Swift-6-F05138?style=flat&logo=swift&logoColor=white)](https://www.swift.org/)
[![Go 1.22+](https://img.shields.io/badge/Go-1.22%2B-00ADD8?style=flat&logo=go&logoColor=white)](https://go.dev/)
[![Zero Dependencies](https://img.shields.io/badge/dependencies-zero-2ea44f?style=flat)](#architecture)

</div>

---

## About

**Loot** is built for photographers who want a fast, distraction-free way to organize and apply Lightroom `.xmp` presets and `.cube` 3D LUTs without opening a heavy full-blown photo editor.

Drop a photo, flip through your library at 120 FPS with arrow keys, hold `Space` to compare against the original, dial in the intensity, and export at full native resolution — or batch-grade an entire folder from the app or terminal.

## Highlights

- **Native macOS experience** — Translucent SwiftUI sidebar, drag & drop folders, favorites, side-by-side comparison (`⌘\`), and instant GPU previews via CoreImage (`CIColorCube` on Metal).
- **Full-resolution exports** — Previews stay snappy while exports always process the original photo at full native resolution (JPEG, PNG, HEIC) preserving EXIF metadata.
- **Built-in preset manager** — Import `.xmp` / `.cube` files, organize them in folders, rename presets (updating `<crs:Name>` / `TITLE`), star favorites, and safely move unused files to Trash.
- **Fast CLI & batch engine** — Zero-dependency Go engine with SHA-256 content-addressed caching and parallel folder processing.

## Architecture

Loot splits cleanly into two lightweight pieces with **zero external dependencies**:

- **`loot` (Go 1.22+):** Parses `.xmp` and `.cube` files, computes $33^3$ 3D LUTs, caches `.cube` + binary `.rgba32f` files in `~/.loot/cache/`, and handles parallel CLI batch exports.
- **`Loot.app` (Swift 6 + SwiftUI + Metal):** Native macOS desktop app (~5 MB self-contained bundle with `loot` embedded) that streams `.rgba32f` LUTs directly to the Metal GPU.

<details>
<summary><strong>Supported <code>.xmp</code> Color Pipeline Details</strong></summary>

Loot compiles Adobe Lightroom `.xmp` adjustments into a $33 \times 33 \times 33$ 3D LUT using a linear RGB + sRGB IEC 61966-2-1 pipeline:

- **White Balance:** Relative (`IncrementalTemperature`, `IncrementalTint`) and Kelvin (`Temperature`, `Tint`)
- **Tone:** `Exposure2012`, `Contrast2012`, `Highlights2012`, `Shadows2012`, `Whites2012`, `Blacks2012`, plus $C^1$-continuous soft highlight roll-off
- **Curves:** 4-zone Parametric Curve, master `ToneCurvePV2012`, and per-channel RGB curves (`Red`, `Green`, `Blue`) via Fritsch–Carlson monotonic cubic splines
- **Color & B&W:** `Vibrance`, `Saturation`, 8-band HSL mixer (`Hue`, `Saturation`, `Luminance`), `PointColors`, and Black & White (`ConvertToGrayscale` + 8-band `GrayMixer`)
- **Color Grading / Split Toning:** Shadows, Midtones, Highlights, and Global wheels (`Hue`, `Saturation`, `Luminance`, `Balance`, `Blending`)
- **Camera Calibration:** `ShadowTint` and row-normalized 3×3 primary `Hue` / `Saturation` matrix

</details>

## Quick Start

### Requirements
- **macOS 14+** with Swift 6 / Command Line Tools (for `Loot.app`)
- **Go 1.22+** (for building the `loot` color engine & CLI)

### Build & Install `Loot.app`

```sh
./scripts/build-macos-app.sh
rm -rf /Applications/Loot.app && mv dist/Loot.app /Applications/
```

Or run directly in development mode:

```sh
go install ./cmd/loot
swift run --package-path macos Loot
```

## CLI Usage

```sh
# Apply a preset to a single photo (by name, relative path, or direct file)
loot apply -preset film/warm -in photo.jpg -out graded.jpg

# Batch-grade an entire folder in parallel (preserving subfolders)
loot apply -preset "Warm Sunset" -in ./trip-photos/ -out ./trip-graded/ -intensity 0.85 -quality 95

# List and sync presets in ~/.loot/presets/
loot list
loot sync

# Convert an .xmp preset to .cube or GPU-ready binary .rgba32f
loot convert -xmp preset.xmp -out output.cube
loot convert -xmp preset.xmp -format rgba32f -out output.rgba32f
```

## Development & Tests

```sh
# Go color engine tests & LUT benchmarks
go test -race ./...
go test -bench=. -benchmem ./internal/lut

# Swift core & Metal GPU tests
swift run --package-path macos LootCoreTests
```
