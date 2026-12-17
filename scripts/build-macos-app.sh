#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
DIST_DIR="$ROOT_DIR/dist"
APP_DIR="$DIST_DIR/Loot.app"
CONTENTS_DIR="$APP_DIR/Contents"
MACOS_DIR="$CONTENTS_DIR/MacOS"
RESOURCES_DIR="$CONTENTS_DIR/Resources"

SVG_ICON="$ROOT_DIR/macos/Resources/AppIcon.svg"
INFO_PLIST="$ROOT_DIR/macos/Resources/Info.plist"

echo "==> Cleaning previous bundle"
rm -rf "$APP_DIR"
mkdir -p "$MACOS_DIR" "$RESOURCES_DIR"

echo "==> Building Go color engine (loot)"
(cd "$ROOT_DIR" && CGO_ENABLED=0 go build -ldflags="-s -w" -o "$RESOURCES_DIR/loot" ./cmd/loot)
chmod +x "$RESOURCES_DIR/loot"

echo "==> Building Swift macOS app (Loot release)"
SWIFT_FLAGS=()
if [[ -n "${SWIFT_BUILD_EXTRA_FLAGS:-}" ]]; then
    # shellcheck disable=SC2206
    SWIFT_FLAGS=($SWIFT_BUILD_EXTRA_FLAGS)
fi
swift build --package-path "$ROOT_DIR/macos" -c release --product Loot ${SWIFT_FLAGS[@]+"${SWIFT_FLAGS[@]}"}
SWIFT_BIN_DIR="$(swift build --package-path "$ROOT_DIR/macos" -c release --show-bin-path ${SWIFT_FLAGS[@]+"${SWIFT_FLAGS[@]}"})"
cp "$SWIFT_BIN_DIR/Loot" "$MACOS_DIR/Loot"
chmod +x "$MACOS_DIR/Loot"

echo "==> Copying Info.plist"
cp "$INFO_PLIST" "$CONTENTS_DIR/Info.plist"

echo "==> Generating AppIcon.icns from macos/Resources/AppIcon.svg"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

PNG_1024="$TMP_DIR/AppIcon_1024.png"
if command -v rsvg-convert >/dev/null 2>&1; then
    rsvg-convert -w 1024 -h 1024 "$SVG_ICON" -o "$PNG_1024"
else
    RASTERIZER="$TMP_DIR/render_svg.swift"
    cat <<'SWIFT' > "$RASTERIZER"
import AppKit
import WebKit

let args = CommandLine.arguments
guard args.count == 3 else { exit(1) }
let svgURL = URL(fileURLWithPath: args[1])
let outURL = URL(fileURLWithPath: args[2])
let svgText = try String(contentsOf: svgURL, encoding: .utf8)

let app = NSApplication.shared
app.setActivationPolicy(.prohibited)

final class SVGRenderer: NSObject, WKNavigationDelegate {
    let webView: WKWebView
    let outURL: URL

    init(outURL: URL) {
        self.outURL = outURL
        let config = WKWebViewConfiguration()
        self.webView = WKWebView(frame: NSRect(x: 0, y: 0, width: 1024, height: 1024), configuration: config)
        self.webView.setValue(false, forKey: "drawsBackground")
        super.init()
        self.webView.navigationDelegate = self
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.15) {
            let snap = WKSnapshotConfiguration()
            snap.rect = CGRect(x: 0, y: 0, width: 1024, height: 1024)
            snap.snapshotWidth = 1024
            webView.takeSnapshot(with: snap) { image, error in
                guard let image, error == nil else {
                    fputs("snapshot error: \(error?.localizedDescription ?? "unknown")\n", stderr)
                    exit(1)
                }
                guard let rep = NSBitmapImageRep(
                    bitmapDataPlanes: nil,
                    pixelsWide: 1024,
                    pixelsHigh: 1024,
                    bitsPerSample: 8,
                    samplesPerPixel: 4,
                    hasAlpha: true,
                    isPlanar: false,
                    colorSpaceName: .deviceRGB,
                    bytesPerRow: 0,
                    bitsPerPixel: 0
                ) else { exit(1) }
                rep.size = NSSize(width: 1024, height: 1024)
                NSGraphicsContext.saveGraphicsState()
                NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
                image.draw(in: NSRect(x: 0, y: 0, width: 1024, height: 1024), from: .zero, operation: .copy, fraction: 1.0)
                NSGraphicsContext.restoreGraphicsState()
                guard let png = rep.representation(using: .png, properties: [:]) else { exit(1) }
                do {
                    try png.write(to: self.outURL)
                    exit(0)
                } catch {
                    fputs("write error: \(error)\n", stderr)
                    exit(1)
                }
            }
        }
    }
}

let html = """
<!doctype html>
<html>
<head><meta charset="utf-8"><style>
html, body { margin: 0; padding: 0; width: 1024px; height: 1024px; background: transparent; overflow: hidden; }
svg { display: block; width: 1024px; height: 1024px; }
</style></head>
<body>\(svgText)</body>
</html>
"""

let renderer = SVGRenderer(outURL: outURL)
renderer.webView.loadHTMLString(html, baseURL: svgURL.deletingLastPathComponent())
app.run()
SWIFT
    swift "$RASTERIZER" "$SVG_ICON" "$PNG_1024"
fi

ICONSET_DIR="$TMP_DIR/AppIcon.iconset"
mkdir -p "$ICONSET_DIR"

for size in 16 32 128 256 512; do
    double=$((size * 2))
    sips -z "$size" "$size" "$PNG_1024" --out "$ICONSET_DIR/icon_${size}x${size}.png" >/dev/null
    sips -z "$double" "$double" "$PNG_1024" --out "$ICONSET_DIR/icon_${size}x${size}@2x.png" >/dev/null
done

iconutil -c icns "$ICONSET_DIR" -o "$RESOURCES_DIR/AppIcon.icns"

echo "==> Applying local ad-hoc code signature"
codesign --force --deep --sign - "$APP_DIR"

echo ""
echo "Built: $APP_DIR"
echo "  - Run locally:          open \"$APP_DIR\""
echo "  - Install to Mac Apps:  rm -rf /Applications/Loot.app && cp -R \"$APP_DIR\" /Applications/"
