#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
version=${1:-${GITHUB_REF_NAME:-dev}}
version=${version#v}
version=${version//\//-}
out=${2:-$root/bin/macos-desktop}
work=$out/.work
bundle=$out/FileTomb.app
tray="$bundle/Contents/Helpers/FileTomb Menu.app"
export MACOSX_DEPLOYMENT_TARGET=12.0
minflag="-mmacosx-version-min=$MACOSX_DEPLOYMENT_TARGET"
export CGO_CFLAGS="${CGO_CFLAGS:--O2 -g} $minflag"
export CGO_CXXFLAGS="${CGO_CXXFLAGS:--O2 -g} $minflag"
export CGO_LDFLAGS="${CGO_LDFLAGS:--O2 -g} $minflag"

mkdir -p "$work" "$bundle/Contents/MacOS" "$bundle/Contents/Resources" "$tray/Contents/MacOS" "$tray/Contents/Resources"

ldflags="-s -w -X github.com/woodfishhhh/obituary/internal/buildinfo.Version=$version"
for arch in amd64 arm64; do
    mkdir -p "$work/$arch"
    GOOS=darwin GOARCH="$arch" CGO_ENABLED=1 go build -trimpath -tags desktop,production -ldflags "$ldflags" -o "$work/$arch/obit-gui" ./cmd/obit-gui
    GOOS=darwin GOARCH="$arch" CGO_ENABLED=1 go build -trimpath -tags desktop -ldflags "$ldflags" -o "$work/$arch/obitd" ./cmd/obitd
    GOOS=darwin GOARCH="$arch" CGO_ENABLED=1 go build -trimpath -tags desktop -ldflags "$ldflags" -o "$work/$arch/obit" ./cmd/obit
done

for name in obit obitd obit-gui; do
    destination="$bundle/Contents/MacOS/$name"
    if [[ $name == obitd ]]; then destination="$tray/Contents/MacOS/$name"; fi
    lipo -create "$work/amd64/$name" "$work/arm64/$name" -output "$destination"
    chmod 755 "$destination"
done
ln -sfn '../Helpers/FileTomb Menu.app/Contents/MacOS/obitd' "$bundle/Contents/MacOS/obitd"

iconset="$work/FileTomb.iconset"
mkdir -p "$iconset"
for size in 16 32 128 256 512; do
    sips -z "$size" "$size" cmd/obit-gui/frontend/dist/icon.png --out "$iconset/icon_${size}x${size}.png"
    sips -z "$((size * 2))" "$((size * 2))" cmd/obit-gui/frontend/dist/icon.png --out "$iconset/icon_${size}x${size}@2x.png"
done
iconutil -c icns "$iconset" -o "$bundle/Contents/Resources/icon.icns"

cat > "$bundle/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
<key>CFBundleDisplayName</key><string>FileTomb</string>
<key>CFBundleExecutable</key><string>obit-gui</string>
<key>CFBundleIconFile</key><string>icon.icns</string>
<key>CFBundleIdentifier</key><string>site.woodfish.obituary.gui</string>
<key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
<key>CFBundleName</key><string>FileTomb</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>$version</string>
<key>CFBundleVersion</key><string>$version</string>
<key>LSMinimumSystemVersion</key><string>$MACOSX_DEPLOYMENT_TARGET</string>
<key>NSDesktopFolderUsageDescription</key><string>FileTomb inspects and moves expired Desktop items to the recoverable graveyard only when you register them, run Space Radar, or enable a Desktop folder policy.</string>
<key>NSDocumentsFolderUsageDescription</key><string>FileTomb inspects files or app receive folders in Documents only when you register them, run Space Radar, or enable a folder policy.</string>
<key>NSDownloadsFolderUsageDescription</key><string>FileTomb inspects and moves expired Downloads items to the recoverable graveyard only when you register them, run Space Radar, or enable a Downloads folder policy.</string>
<key>NSHighResolutionCapable</key><true/>
<key>NSRemovableVolumesUsageDescription</key><string>FileTomb keeps a per-volume recoverable graveyard on external drives so expiring files on those drives can be buried and resurrected in place without copying.</string>
</dict>
</plist>
PLIST

plutil -lint "$bundle/Contents/Info.plist"
# Notification Center authorizes the bundle's main executable, not a sibling tool.
cp "$bundle/Contents/Resources/icon.icns" "$tray/Contents/Resources/"
plist="$tray/Contents/Info.plist"
cp "$bundle/Contents/Info.plist" "$plist"
plutil -replace CFBundleExecutable -string obitd "$plist"
plutil -replace CFBundleIdentifier -string site.woodfish.obituary.tray "$plist"
plutil -insert LSUIElement -bool true "$plist"
bash "$root/scripts/check-macos-target.sh" "$bundle"
codesign --force --sign - "$tray"
codesign --force --sign - "$bundle/Contents/MacOS/obit"
codesign --force --sign - "$bundle"
codesign --verify --deep --strict "$bundle"

dmg_stage="$work/dmg-stage"
rm -rf "$dmg_stage"
mkdir -p "$dmg_stage"
ditto "$bundle" "$dmg_stage/FileTomb.app"
ln -s /Applications "$dmg_stage/Applications"

dmg="$out/FileTomb-${version}-darwin-universal.dmg"
hdiutil create -volname FileTomb -srcfolder "$dmg_stage" -ov -format UDZO "$dmg" >/dev/null
rm -rf "$dmg_stage"
hdiutil verify "$dmg" >/dev/null
(cd "$out" && shasum -a 256 "$(basename "$dmg")" > checksums.txt)

file "$bundle/Contents/MacOS/obit-gui" "$bundle/Contents/MacOS/obitd" "$bundle/Contents/MacOS/obit"
printf '%s\n' "$bundle" "$dmg" "$out/checksums.txt"
