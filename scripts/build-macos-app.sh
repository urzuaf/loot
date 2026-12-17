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
swift build --package-path "$ROOT_DIR/macos" -c release --product Loot "${SWIFT_FLAGS[@]}"
SWIFT_BIN_DIR="$(swift build --package-path "$ROOT_DIR/macos" -c release --show-bin-path "${SWIFT_FLAGS[@]}")"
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
    qlmanage -t -s 1024 -o "$TMP_DIR" "$SVG_ICON" >/dev/null 2>&1
    QL_OUT="$TMP_DIR/$(basename "$SVG_ICON").png"
    if [[ ! -f "$QL_OUT" ]]; then
        echo "error: failed to rasterize $SVG_ICON using qlmanage" >&2
        exit 1
    fi
    mv "$QL_OUT" "$PNG_1024"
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
