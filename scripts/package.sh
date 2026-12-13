#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

VERSION_ARG=""
ARCH_ARG=""
SKIP_FRONTEND=0
OUT_DIR="dist"

usage() {
  cat <<'EOF'
Usage: scripts/package.sh [options]
  --version <ver>     Application version (e.g. 0.1.0 or v0.1.0)
  --arch <arch>       Target arch (macOS: universal|arm64|amd64; Linux: amd64|arm64)
  --skip-frontend     Skip bindings generation and frontend build (requires existing frontend/dist)
  --out-dir <dir>     Output directory (default: dist)
  -h, --help          Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --version)
      VERSION_ARG="${2:?missing value for --version}"
      shift 2
      ;;
    --arch)
      ARCH_ARG="${2:?missing value for --arch}"
      shift 2
      ;;
    --skip-frontend)
      SKIP_FRONTEND=1
      shift
      ;;
    --out-dir)
      OUT_DIR="${2:?missing value for --out-dir}"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

resolve_version() {
  local raw="${VERSION_ARG:-${APP_VERSION:-}}"
  if [[ -z "$raw" ]]; then
    raw="$(git describe --tags --exact-match 2>/dev/null || true)"
  fi
  if [[ -z "$raw" ]]; then
    raw="0.0.1-dev"
  fi
  VERSION="${raw#v}"
  if [[ "$VERSION" =~ ^([0-9]+\.[0-9]+\.[0-9]+) ]]; then
    NUMERIC_VERSION="${BASH_REMATCH[1]}"
  else
    NUMERIC_VERSION="0.0.1"
  fi
}

resolve_version
mkdir -p "$OUT_DIR" "$ROOT_DIR/bin"

if [[ "$SKIP_FRONTEND" -eq 0 ]]; then
  "$ROOT_DIR/scripts/build_frontend.sh"
fi

if [[ ! -d "$ROOT_DIR/frontend/dist" ]] || [[ -z "$(ls -A "$ROOT_DIR/frontend/dist" 2>/dev/null)" ]]; then
  echo "error: frontend/dist is empty or missing. Run scripts/build_frontend.sh first." >&2
  exit 1
fi

OS="$(uname -s)"

if [[ "$OS" == "Darwin" ]]; then
  ARCH="${ARCH_ARG:-universal}"
  LDFLAGS="-w -s -X main.version=${VERSION}"
  export GOOS=darwin
  export CGO_ENABLED=1
  export MACOSX_DEPLOYMENT_TARGET=12.0
  export CGO_CFLAGS="-mmacosx-version-min=12.0"
  export CGO_LDFLAGS="-mmacosx-version-min=12.0"

  BIN_PATH="$ROOT_DIR/bin/ClipHub"
  if [[ "$ARCH" == "universal" ]]; then
    echo "==> Building macOS arm64 + amd64 slices (${VERSION})"
    GOARCH=arm64 go build -tags production -trimpath -buildvcs=false -ldflags "$LDFLAGS" -o "$ROOT_DIR/bin/ClipHub-arm64" .
    GOARCH=amd64 go build -tags production -trimpath -buildvcs=false -ldflags "$LDFLAGS" -o "$ROOT_DIR/bin/ClipHub-amd64" .
    lipo -create -output "$BIN_PATH" "$ROOT_DIR/bin/ClipHub-arm64" "$ROOT_DIR/bin/ClipHub-amd64"
    rm -f "$ROOT_DIR/bin/ClipHub-arm64" "$ROOT_DIR/bin/ClipHub-amd64"
  else
    echo "==> Building macOS ${ARCH} (${VERSION})"
    GOARCH="$ARCH" go build -tags production -trimpath -buildvcs=false -ldflags "$LDFLAGS" -o "$BIN_PATH" .
  fi

  APP_BUNDLE="$OUT_DIR/ClipHub.app"
  rm -rf "$APP_BUNDLE"
  mkdir -p "$APP_BUNDLE/Contents/MacOS" "$APP_BUNDLE/Contents/Resources"
  cp "$BIN_PATH" "$APP_BUNDLE/Contents/MacOS/ClipHub"
  chmod +x "$APP_BUNDLE/Contents/MacOS/ClipHub"
  cp "$ROOT_DIR/build/darwin/icons.icns" "$APP_BUNDLE/Contents/Resources/icons.icns"

  sed \
    -e "s|__VERSION__|${VERSION}|g" \
    -e "s|__NUMERIC_VERSION__|${NUMERIC_VERSION}|g" \
    "$ROOT_DIR/build/darwin/Info.plist.tmpl" > "$APP_BUNDLE/Contents/Info.plist"

  xattr -cr "$APP_BUNDLE"
  if [[ -n "${APPLE_SIGNING_IDENTITY:-}" ]]; then
    echo "==> Signing ClipHub.app with Developer ID"
    codesign --force --deep --options runtime --timestamp --sign "$APPLE_SIGNING_IDENTITY" "$APP_BUNDLE"
  else
    echo "==> Ad-hoc signing ClipHub.app"
    codesign --force --deep --sign - "$APP_BUNDLE"
  fi
  codesign --verify --deep --strict "$APP_BUNDLE"

  DMG_STAGE="$(mktemp -d)"
  trap 'rm -rf "$DMG_STAGE"' EXIT
  ditto "$APP_BUNDLE" "$DMG_STAGE/ClipHub.app"
  ln -s /Applications "$DMG_STAGE/Applications"

  DMG_PATH="$OUT_DIR/ClipHub-${VERSION}-darwin-${ARCH}.dmg"
  rm -f "$DMG_PATH"
  hdiutil create -volname "ClipHub" -srcfolder "$DMG_STAGE" -ov -format UDZO "$DMG_PATH"

  if [[ -n "${APPLE_NOTARY_KEY_PATH:-}" ]] && [[ -n "${APPLE_NOTARY_KEY_ID:-}" ]] && [[ -n "${APPLE_NOTARY_ISSUER_ID:-}" ]]; then
    echo "==> Notarizing and stapling $DMG_PATH"
    xcrun notarytool submit "$DMG_PATH" \
      --key "$APPLE_NOTARY_KEY_PATH" \
      --key-id "$APPLE_NOTARY_KEY_ID" \
      --issuer "$APPLE_NOTARY_ISSUER_ID" \
      --wait
    xcrun stapler staple "$DMG_PATH"
  fi

  echo "==> Created macOS package: $DMG_PATH"

elif [[ "$OS" == "Linux" ]]; then
  if ! command -v wails3 >/dev/null 2>&1; then
    echo "error: wails3 CLI is required for Linux .deb/.rpm packaging." >&2
    exit 1
  fi

  ARCH="${ARCH_ARG:-$(go env GOARCH)}"
  BIN_PATH="$ROOT_DIR/bin/cliphub"
  LDFLAGS="-w -s -X main.version=${VERSION}"

  echo "==> Building Linux ${ARCH} (${VERSION})"
  GOOS=linux GOARCH="$ARCH" CGO_ENABLED=1 \
    go build -tags production -trimpath -buildvcs=false -ldflags "$LDFLAGS" -o "$BIN_PATH" .

  TMP_NFPM="$(mktemp --suffix=.yaml)"
  TMP_PKG_DIR="$(mktemp -d)"
  TMP_TAR_DIR="$(mktemp -d)"
  cleanup_linux() {
    rm -f "$TMP_NFPM"
    rm -rf "$TMP_PKG_DIR" "$TMP_TAR_DIR"
  }
  trap cleanup_linux EXIT

  sed \
    -e "s|__ARCH__|${ARCH}|g" \
    -e "s|__VERSION__|${VERSION}|g" \
    "$ROOT_DIR/build/linux/nfpm/nfpm.yaml.tmpl" > "$TMP_NFPM"

  wails3 tool package -name cliphub -format deb -config "$TMP_NFPM" -out "$TMP_PKG_DIR"
  wails3 tool package -name cliphub -format rpm -config "$TMP_NFPM" -out "$TMP_PKG_DIR"

  DEB_OUT="$OUT_DIR/ClipHub-${VERSION}-linux-${ARCH}.deb"
  RPM_OUT="$OUT_DIR/ClipHub-${VERSION}-linux-${ARCH}.rpm"
  TAR_OUT="$OUT_DIR/ClipHub-${VERSION}-linux-${ARCH}.tar.gz"

  mv "$TMP_PKG_DIR/cliphub.deb" "$DEB_OUT"
  mv "$TMP_PKG_DIR/cliphub.rpm" "$RPM_OUT"

  cp "$BIN_PATH" "$TMP_TAR_DIR/cliphub"
  cp "$ROOT_DIR/build/linux/cliphub.desktop" "$TMP_TAR_DIR/cliphub.desktop"
  cp "$ROOT_DIR/internal/assets/icons/app-icon-512.png" "$TMP_TAR_DIR/cliphub.png"
  tar -C "$TMP_TAR_DIR" -czf "$TAR_OUT" cliphub cliphub.desktop cliphub.png

  echo "==> Created Linux packages:"
  echo "    $DEB_OUT"
  echo "    $RPM_OUT"
  echo "    $TAR_OUT"
else
  echo "error: unsupported OS '$OS' for package.sh (use scripts/package.ps1 on Windows)" >&2
  exit 1
fi
