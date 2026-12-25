#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${VERSION:-1.0.0}"
ARCHS="${ARCHS:-arm64 amd64}"
APP="dist/LocalFly.app"
SDKROOT="$(xcrun --sdk macosx --show-sdk-path)"
export SDKROOT
mkdir -p build dist
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
go mod download all

binaries=()
for arch in $ARCHS; do
  case "$arch" in
    arm64) clangarch=arm64 ;;
    amd64) clangarch=x86_64 ;;
    *) echo "Unsupported architecture: $arch" >&2; exit 1 ;;
  esac
  echo "Building macOS ${arch}…"
  CGO_ENABLED=1 GOOS=darwin GOARCH="$arch" CC="$(xcrun --find clang)" \
    CGO_CFLAGS="-arch $clangarch -isysroot $SDKROOT -mmacosx-version-min=12.0" \
    CGO_LDFLAGS="-arch $clangarch -isysroot $SDKROOT -mmacosx-version-min=12.0" \
    go build -trimpath -ldflags="-s -w" -o "build/localfly-$arch" .
  binaries+=("build/localfly-$arch")
done
lipo -create "${binaries[@]}" -output "$APP/Contents/MacOS/LocalFly"
chmod +x "$APP/Contents/MacOS/LocalFly"
go run scripts/verify-binary.go "$APP/Contents/MacOS/LocalFly" darwin "${ARCHS// /,}"

swift scripts/make-icon.swift build/LocalFly.iconset
iconutil -c icns build/LocalFly.iconset -o "$APP/Contents/Resources/LocalFly.icns"

cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>LocalFly</string>
<key>CFBundleIdentifier</key><string>app.localfly.desktop</string>
<key>CFBundleName</key><string>LocalFly</string>
<key>CFBundleDisplayName</key><string>LocalFly</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>$VERSION</string>
<key>CFBundleVersion</key><string>$VERSION</string>
<key>CFBundleIconFile</key><string>LocalFly.icns</string>
<key>LSMinimumSystemVersion</key><string>12.0</string>
<key>LSApplicationCategoryType</key><string>public.app-category.utilities</string>
<key>NSHighResolutionCapable</key><true/>
<key>NSSupportsAutomaticGraphicsSwitching</key><true/>
<key>NSLocalNetworkUsageDescription</key><string>LocalFly 需要发现同一局域网的设备，并直接传输文字、图片和文件。所有数据保存在本机。</string>
<key>NSBonjourServices</key><array><string>_localfly._tcp</string></array>
<key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict>
</dict></plist>
PLIST
plutil -lint "$APP/Contents/Info.plist"

go run scripts/notices.go "$APP/Contents/Resources/THIRD_PARTY_NOTICES.txt"
cp LICENSE "$APP/Contents/Resources/LICENSE"

if [ -n "${SIGN_IDENTITY:-}" ]; then
  codesign --force --options runtime --timestamp --sign "$SIGN_IDENTITY" "$APP"
else
  codesign --force --sign - "$APP"
fi
codesign --verify --deep --strict "$APP"

stage="$(mktemp -d "${TMPDIR:-/tmp}/localfly-dmg.XXXXXX")"
trap 'rm -rf "$stage"' EXIT
ditto "$APP" "$stage/LocalFly.app"
ln -s /Applications "$stage/Applications"
cp docs/INSTALL_zh-CN.txt "$stage/安装说明.txt"
if [[ "$ARCHS" == *arm64* && "$ARCHS" == *amd64* ]]; then suffix=universal; else suffix="$ARCHS"; fi
dmg="dist/LocalFly-$VERSION-$suffix.dmg"
hdiutil create -volname LocalFly -srcfolder "$stage" -ov -format UDZO -fs HFS+ "$dmg"
if [ -n "${SIGN_IDENTITY:-}" ]; then codesign --force --timestamp --sign "$SIGN_IDENTITY" "$dmg"; fi
if [ -n "${NOTARY_PROFILE:-}" ]; then
  if [ -z "${SIGN_IDENTITY:-}" ]; then echo "NOTARY_PROFILE requires SIGN_IDENTITY" >&2; exit 1; fi
  xcrun notarytool submit "$dmg" --keychain-profile "$NOTARY_PROFILE" --wait
  xcrun stapler staple "$dmg"
fi
shasum -a 256 "$dmg" > "$dmg.sha256"
echo "Ready: $dmg"
lipo -archs "$APP/Contents/MacOS/LocalFly"
