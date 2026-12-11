#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

APP_NAME="Daystack"
PRODUCT_VERSION="$(python3 -c 'import json;print(json.load(open("wails.json"))["info"]["productVersion"])')"
VERSION="${1:-$PRODUCT_VERSION}"
APP="build/bin/$APP_NAME.app"
OUT="release"
DMG="$OUT/$APP_NAME-$VERSION-macos-universal.dmg"

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "error: macOS builds must run on macOS" >&2
  exit 1
fi

if command -v wails >/dev/null 2>&1; then
  WAILS="$(command -v wails)"
else
  WAILS="$(go env GOPATH)/bin/wails"
fi
if [[ ! -x "$WAILS" ]]; then
  echo "error: Wails CLI not found. Install it with:" >&2
  echo "  go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2" >&2
  exit 1
fi

echo "==> Building $APP_NAME $VERSION for darwin/universal"
"$WAILS" build -clean -platform darwin/universal -trimpath \
  -ldflags "-s -w -X main.version=$VERSION"

if [[ ! -d "$APP" ]]; then
  echo "error: app bundle not found at $APP" >&2
  exit 1
fi

if [[ -n "${CODESIGN_IDENTITY:-}" ]]; then
  echo "==> Signing app with: $CODESIGN_IDENTITY"
  codesign --force --deep --options runtime --timestamp \
    --sign "$CODESIGN_IDENTITY" "$APP"
  codesign --verify --deep --strict --verbose=2 "$APP"
else
  echo "==> Skipping code signing (CODESIGN_IDENTITY not set)"
fi

if [[ -n "${APPLE_ID:-}" && -n "${APPLE_TEAM_ID:-}" && -n "${APPLE_APP_PASSWORD:-}" ]]; then
  if [[ -z "${CODESIGN_IDENTITY:-}" ]]; then
    echo "error: notarization requires CODESIGN_IDENTITY" >&2
    exit 1
  fi
  echo "==> Notarizing app (this can take a few minutes)"
  ZIP="$(mktemp -d)/$APP_NAME.zip"
  ditto -c -k --keepParent "$APP" "$ZIP"
  xcrun notarytool submit "$ZIP" \
    --apple-id "$APPLE_ID" \
    --team-id "$APPLE_TEAM_ID" \
    --password "$APPLE_APP_PASSWORD" \
    --wait
  xcrun stapler staple "$APP"
  xcrun stapler validate "$APP"
  rm -rf "$(dirname "$ZIP")"
else
  echo "==> Skipping notarization (APPLE_ID / APPLE_TEAM_ID / APPLE_APP_PASSWORD not set)"
fi

echo "==> Creating DMG"
rm -rf "$OUT"
mkdir -p "$OUT/stage"
cp -R "$APP" "$OUT/stage/"
ln -s /Applications "$OUT/stage/Applications"
hdiutil create \
  -volname "$APP_NAME $VERSION" \
  -srcfolder "$OUT/stage" \
  -ov -format UDZO \
  "$DMG" >/dev/null
rm -rf "$OUT/stage"

if [[ -n "${CODESIGN_IDENTITY:-}" ]]; then
  codesign --force --timestamp --sign "$CODESIGN_IDENTITY" "$DMG"
fi

shasum -a 256 "$DMG" | tee "$DMG.sha256"
echo "==> Done: $DMG"
