#!/usr/bin/env bash
# Assemble HomeShell.app from natively-built binaries.
# Usage: MACOSX_DEPLOYMENT_TARGET=<min-macos> \
#   build-app.sh <version> <homeshell-bin> <desktop-bin> <icns> <app-path>
set -euo pipefail
version="$1"; hs_bin="$2"; desktop_bin="$3"; icns="$4"; app="$5"
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
sed -e "s/__VERSION__/$version/" -e "s/__MIN_MACOS__/${MACOSX_DEPLOYMENT_TARGET:?set by the Makefile}/" \
  packaging/macos/Info.plist > "$app/Contents/Info.plist"
cp "$hs_bin" "$app/Contents/MacOS/homeshell"
cp "$desktop_bin" "$app/Contents/MacOS/homeshell-desktop"
# No binary may need a later macOS than the app declares. One that runs on an
# older macOS too is fine: Go sets its own minimum on what it links itself.
for bin in "$app"/Contents/MacOS/*; do
  minos=$(otool -l "$bin" | awk '/LC_BUILD_VERSION/{f=1} f && $1=="minos"{print $2; exit}')
  awk -v needs="$minos" -v declared="$MACOSX_DEPLOYMENT_TARGET" 'BEGIN {
    if (split(needs, n, ".") == 0) exit 1
    split(declared, d, ".")
    for (i = 1; i <= 3; i++) if (n[i] + 0 != d[i] + 0) exit (n[i] + 0 > d[i] + 0)
  }' || {
    echo "$bin needs macOS ${minos:-(unknown)}, later than the $MACOSX_DEPLOYMENT_TARGET of the app" \
      "(built without the deployment target? If Go raised its minimum, bump MACOS_MIN" \
      "in the Makefile)" >&2; exit 1; }
done
cp "$icns" "$app/Contents/Resources/homeshell.icns"
cp LICENSE NOTICE.md "$app/Contents/Resources/"
# The daemon embeds herdr's detection manifests; Apache-2.0 requires its license.
cp packaging/THIRD-PARTY-NOTICES.txt "$app/Contents/Resources/"
mkdir -p "$app/Contents/Resources/licenses/herdr"
cp daemon/internal/detect/manifests/herdr/LICENSE "$app/Contents/Resources/licenses/herdr/LICENSE"
# Sign ad hoc. Signing the bundle gives its main executable the bundle's
# identifier, which macOS requires of an executable that posts notifications as
# the app. The daemon is signed first because a bundle cannot be signed around
# unsigned code, which is what Go links for amd64.
codesign --force --sign - --identifier org.eclipse.homeshell.daemon "$app/Contents/MacOS/homeshell"
codesign --force --sign - "$app"
codesign --verify --strict "$app"
bundle_id=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$app/Contents/Info.plist")
signed_as=$(codesign --display --verbose=2 "$app/Contents/MacOS/homeshell-desktop" 2>&1 | sed -n 's/^Identifier=//p')
[ "$signed_as" = "$bundle_id" ] || {
  echo "homeshell-desktop is signed as '$signed_as', want '$bundle_id'" >&2; exit 1; }
# TODO(signing): sign with a Developer ID and notarize via the Eclipse Foundation
# signing service here once project credentials are wired (see docs/DEV.md,
# "Releases").
