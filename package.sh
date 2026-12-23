#!/usr/bin/env bash
set -euo pipefail

# Navigate to project root
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

APP_NAME="UMMC"
BUNDLE_ID="com.siemvk.UMMC"
VERSION="1.0.0"
OUTPUT_DIR="."
BUILD_UNIVERSAL=1

# Parse arguments
for arg in "$@"; do
    case "$arg" in
        --native)
            BUILD_UNIVERSAL=0
            ;;
        --universal)
            BUILD_UNIVERSAL=1
            ;;
        *)
            if [ -z "${VERSION_SET:-}" ]; then
                VERSION="$arg"
                VERSION_SET=1
            else
                OUTPUT_DIR="$arg"
            fi
            ;;
    esac
done

APP_BUNDLE="$OUTPUT_DIR/$APP_NAME.app"
CONTENTS_DIR="$APP_BUNDLE/Contents"
MACOS_DIR="$CONTENTS_DIR/MacOS"
RESOURCES_DIR="$CONTENTS_DIR/Resources"

echo "==> Packaging $APP_NAME.app (v$VERSION)..."

# 1. Check prerequisites
if ! command -v go >/dev/null 2>&1; then
    echo "Error: 'go' is not installed or not in PATH." >&2
    exit 1
fi

# 2. Prepare app bundle directory (prefer an existing universal xdelta3 for universal builds)
XDELTA_SRC=""
TEMP_XDELTA=""
if [ "$BUILD_UNIVERSAL" -eq 1 ] && [ -f "$MACOS_DIR/xdelta3" ] && command -v lipo >/dev/null 2>&1; then
    EXISTING_ARCHS="$(lipo -archs "$MACOS_DIR/xdelta3" 2>/dev/null || true)"
    if [[ "$EXISTING_ARCHS" == *"x86_64"* && "$EXISTING_ARCHS" == *"arm64"* ]]; then
        TEMP_XDELTA="$(mktemp -t ummc_xdelta3_XXXXXX)"
        cp "$MACOS_DIR/xdelta3" "$TEMP_XDELTA"
        XDELTA_SRC="$TEMP_XDELTA"
    fi
fi
if [ -z "$XDELTA_SRC" ]; then
    XDELTA_SRC="$(command -v xdelta3 || true)"
fi
if [ -z "$XDELTA_SRC" ] && [ -f "/opt/homebrew/bin/xdelta3" ]; then
    XDELTA_SRC="/opt/homebrew/bin/xdelta3"
elif [ -z "$XDELTA_SRC" ] && [ -f "/usr/local/bin/xdelta3" ]; then
    XDELTA_SRC="/usr/local/bin/xdelta3"
fi
if [ -z "$XDELTA_SRC" ] && [ -f "$MACOS_DIR/xdelta3" ]; then
    TEMP_XDELTA="$(mktemp -t ummc_xdelta3_XXXXXX)"
    cp "$MACOS_DIR/xdelta3" "$TEMP_XDELTA"
    XDELTA_SRC="$TEMP_XDELTA"
fi

rm -rf "$APP_BUNDLE"
mkdir -p "$MACOS_DIR" "$RESOURCES_DIR"

if [ -n "$XDELTA_SRC" ]; then
    echo "==> Bundling xdelta3 from $XDELTA_SRC..."
    cp "$XDELTA_SRC" "$MACOS_DIR/xdelta3"
    chmod +x "$MACOS_DIR/xdelta3"
    [ -n "$TEMP_XDELTA" ] && rm -f "$TEMP_XDELTA"
else
    echo "Warning: xdelta3 not found; bundle will rely on system xdelta3." >&2
fi

# 3. Build Go executable (Universal binary via lipo for Apple Silicon + Intel)
if [ "$BUILD_UNIVERSAL" -eq 1 ] && command -v lipo >/dev/null 2>&1; then
    echo "==> Building Universal Mach-O binary (arm64 + amd64) with lipo..."
    BUILD_TEMP="$(mktemp -d -t ummc_build_XXXXXX)"
    
    CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w" -o "$BUILD_TEMP/UMMC_arm64" .
    CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 go build -ldflags="-s -w" -o "$BUILD_TEMP/UMMC_amd64" .
    
    lipo -create -output "$MACOS_DIR/$APP_NAME" "$BUILD_TEMP/UMMC_arm64" "$BUILD_TEMP/UMMC_amd64"
    rm -rf "$BUILD_TEMP"
else
    echo "==> Building native Go binary..."
    go build -ldflags="-s -w" -o "$MACOS_DIR/$APP_NAME" .
fi
chmod +x "$MACOS_DIR/$APP_NAME"

# 4. Generate App Icon
echo "==> Processing application icon..."
ICON_SRC="assets/icon.icon"
IMAGE_SRC="$ICON_SRC/Assets/Image.png"

if command -v actool >/dev/null 2>&1 && [ -d "$ICON_SRC" ]; then
    TEMP_PLIST="$(mktemp -t actool_plist_XXXXXX.plist)"
    actool --compile "$RESOURCES_DIR" \
           --platform macosx \
           --minimum-deployment-target 11.0 \
           --app-icon icon \
           --output-partial-info-plist "$TEMP_PLIST" \
           "$ICON_SRC" >/dev/null 2>&1 || true
    rm -f "$TEMP_PLIST"
fi

# Fallback to sips + iconutil if actool didn't produce icon.icns
if [ ! -f "$RESOURCES_DIR/icon.icns" ] && [ -f "$IMAGE_SRC" ] && command -v iconutil >/dev/null 2>&1 && command -v sips >/dev/null 2>&1; then
    TEMP_ICONSET="$(mktemp -d -t iconset_XXXXXX.iconset)"
    sips -z 16 16     "$IMAGE_SRC" --out "$TEMP_ICONSET/icon_16x16.png" >/dev/null 2>&1
    sips -z 32 32     "$IMAGE_SRC" --out "$TEMP_ICONSET/icon_16x16@2x.png" >/dev/null 2>&1
    sips -z 32 32     "$IMAGE_SRC" --out "$TEMP_ICONSET/icon_32x32.png" >/dev/null 2>&1
    sips -z 64 64     "$IMAGE_SRC" --out "$TEMP_ICONSET/icon_32x32@2x.png" >/dev/null 2>&1
    sips -z 128 128   "$IMAGE_SRC" --out "$TEMP_ICONSET/icon_128x128.png" >/dev/null 2>&1
    sips -z 256 256   "$IMAGE_SRC" --out "$TEMP_ICONSET/icon_128x128@2x.png" >/dev/null 2>&1
    sips -z 256 256   "$IMAGE_SRC" --out "$TEMP_ICONSET/icon_256x256.png" >/dev/null 2>&1
    sips -z 512 512   "$IMAGE_SRC" --out "$TEMP_ICONSET/icon_256x256@2x.png" >/dev/null 2>&1
    sips -z 512 512   "$IMAGE_SRC" --out "$TEMP_ICONSET/icon_512x512.png" >/dev/null 2>&1
    sips -z 1024 1024 "$IMAGE_SRC" --out "$TEMP_ICONSET/icon_512x512@2x.png" >/dev/null 2>&1
    iconutil -c icns "$TEMP_ICONSET" -o "$RESOURCES_DIR/icon.icns"
    rm -rf "$TEMP_ICONSET"
fi

# 5. Create Info.plist
echo "==> Creating Info.plist..."
cat << EOF > "$CONTENTS_DIR/Info.plist"
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundlePackageType</key>
    <string>APPL</string>
    <key>CFBundleInfoDictionaryVersion</key>
    <string>6.0</string>
    <key>CFBundleName</key>
    <string>$APP_NAME</string>
    <key>CFBundleDisplayName</key>
    <string>$APP_NAME</string>
    <key>CFBundleIdentifier</key>
    <string>$BUNDLE_ID</string>
    <key>CFBundleVersion</key>
    <string>$VERSION</string>
    <key>CFBundleShortVersionString</key>
    <string>$VERSION</string>
    <key>CFBundleExecutable</key>
    <string>$APP_NAME</string>
    <key>CFBundleIconFile</key>
    <string>icon</string>
    <key>CFBundleIconName</key>
    <string>icon</string>
    <key>LSMinimumSystemVersion</key>
    <string>11.0</string>
    <key>NSHighResolutionCapable</key>
    <true/>
    <key>NSPrincipalClass</key>
    <string>NSApplication</string>
    <key>NSSupportsAutomaticGraphicsSwitching</key>
    <true/>
</dict>
</plist>
EOF

# 6. Ad-hoc code sign bundle
if command -v codesign >/dev/null 2>&1; then
    echo "==> Signing application bundle..."
    codesign --force --deep --sign - "$APP_BUNDLE" >/dev/null 2>&1 || true
fi

echo "==> Successfully created: $APP_BUNDLE"
lipo -info "$MACOS_DIR/$APP_NAME" 2>/dev/null || file "$MACOS_DIR/$APP_NAME"
echo "    Run it with: open \"$APP_BUNDLE\""
