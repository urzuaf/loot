<div align="center">

<img src="macos/Resources/AppIcon.svg" width="108" height="108" alt="Loot App Icon" />

# Loot

**A small macOS app and Go CLI for organizing and applying `.xmp` presets and `.cube` 3D LUTs.**

[![macOS 14+](https://img.shields.io/badge/macOS-14%2B-000000?style=flat&logo=apple&logoColor=white)](https://www.apple.com/macos/)
[![Swift 6](https://img.shields.io/badge/Swift-6-F05138?style=flat&logo=swift&logoColor=white)](https://www.swift.org/)
[![Go 1.22+](https://img.shields.io/badge/Go-1.22%2B-00ADD8?style=flat&logo=go&logoColor=white)](https://go.dev/)
[![Zero Dependencies](https://img.shields.io/badge/dependencies-zero-2ea44f?style=flat)](#how-it-works)

</div>
<p align="center">
  <img width="860" height="481" alt="demo" src="https://github.com/user-attachments/assets/18f9c39d-7acb-44e2-b6c1-5ea51670fe05" />
</p>
---

## About

**Loot** started as a personal tool for a simple workflow: drop a photo, browse Lightroom `.xmp` presets and `.cube` LUTs with the keyboard, tweak intensity, and export — without opening a full photo editor.

It is intentionally small and focused. It does not try to replace Lightroom or Photoshop; it just applies presets cleanly, manages your library in folders and favorites, and lets you batch-process folders from the app or the terminal.

## What It Does

- **macOS desktop app (`Loot.app`):** Browse presets with `↑`/`↓`, hold `Space` to check the original, toggle side-by-side comparison (`⌘\`), adjust intensity, and organize presets into folders and favorites.
- **Full-resolution exports:** Saves the original photo at its native resolution in JPEG, PNG, or HEIC (keeping EXIF metadata), or batch-processes an entire folder.
- **Standalone CLI (`loot`):** Syncs `~/.loot/presets/`, converts `.xmp` files to `.cube` or binary `.rgba32f` LUTs, and applies presets to single photos or folders in parallel.

## How It Works

Two small parts, no external dependencies:

- **`loot` (Go 1.22+):** Parses `.xmp` and `.cube` files, builds 3D LUTs, caches `.cube` and `.rgba32f` files in `~/.loot/cache/`, and runs parallel CLI batch exports.
- **`Loot.app` (Swift 6 + SwiftUI + CoreImage):** Native macOS UI (~5 MB bundle with `loot` embedded) that applies the cached `.rgba32f` LUTs on the GPU via `CIColorCube`.

<details>
<summary><strong>Supported <code>.xmp</code> adjustments</strong></summary>

Adobe Lightroom `.xmp` presets are compiled into a $33 \times 33 \times 33$ 3D LUT (linear RGB + sRGB IEC 61966-2-1):

- **White Balance:** `IncrementalTemperature`, `IncrementalTint`, `Temperature`, `Tint`
- **Tone:** `Exposure2012`, `Contrast2012`, `Highlights2012`, `Shadows2012`, `Whites2012`, `Blacks2012`, with soft highlight roll-off
- **Curves:** Parametric 4-zone curve, master `ToneCurvePV2012`, and per-channel RGB curves (`Red`, `Green`, `Blue`)
- **Color & B&W:** `Vibrance`, `Saturation`, 8-band HSL (`Hue`, `Saturation`, `Luminance`), `PointColors`, and `ConvertToGrayscale` + `GrayMixer`
- **Color Grading / Split Toning:** Shadows, Midtones, Highlights, and Global wheels (`Hue`, `Saturation`, `Luminance`, `Balance`, `Blending`)
- **Camera Calibration:** `ShadowTint` and 3×3 primary `Hue` / `Saturation` matrix

</details>

## Quick Start

### Requirements
- **macOS 14+** with Swift 6 / Command Line Tools (for `Loot.app`)
- **Go 1.22+** (for `loot`)

### Build & Install `Loot.app`

```sh
./scripts/build-macos-app.sh
rm -rf /Applications/Loot.app && mv dist/Loot.app /Applications/
```

Or run in development mode:

```sh
go install ./cmd/loot
swift run --package-path macos Loot
```

## Shortcuts

| Shortcut | Action |
| :--- | :--- |
| `⌘O` or Drag & Drop | Open a photo (JPEG, PNG, HEIC, TIFF) |
| `↑` / `↓` | Switch presets |
| Hold `Space` | Show original |
| `⌘\` | Side-by-side comparison |
| `⌘I` / `⇧⌘N` | Import presets · New folder |
| `⌘E` / `⇧⌘E` | Export photo · Batch export folder |
| `⌘=` / `⌘-` / `⌘0` | Zoom in · Zoom out · Reset zoom |
| `⌘R` | Re-sync presets |

## CLI

```sh
# Single photo (by preset name, relative path, or direct .xmp/.cube file)
loot apply -preset film/warm -in photo.jpg -out graded.jpg

# Batch-process a folder recursively (preserving subfolders)
loot apply -preset "Warm Sunset" -in ./trip-photos/ -out ./trip-graded/ -intensity 0.85 -quality 95

# List and sync ~/.loot/presets/
loot list
loot sync

# Convert an .xmp preset to .cube or .rgba32f
loot convert -xmp preset.xmp -out output.cube
loot convert -xmp preset.xmp -format rgba32f -out output.rgba32f
```

## Tests

```sh
go test -race ./...
swift run --package-path macos LootCoreTests
```

---

<sub>Demo photo by [LaPuerta Gela](https://unsplash.com/@lapuertagela) on Unsplash.</sub>
