#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

if ! command -v wails3 >/dev/null 2>&1; then
  echo "error: wails3 CLI not found on PATH." >&2
  echo "install with: CGO_ENABLED=0 go install -tags purego github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0" >&2
  exit 1
fi

CREATED_PLACEHOLDER=0
cleanup() {
  if [[ "$CREATED_PLACEHOLDER" -eq 1 ]]; then
    rm -f "$ROOT_DIR/frontend/dist/.keep"
    rmdir "$ROOT_DIR/frontend/dist" 2>/dev/null || true
  fi
}
trap cleanup EXIT

if [[ ! -d "$ROOT_DIR/frontend/dist" ]] || [[ -z "$(ls -A "$ROOT_DIR/frontend/dist" 2>/dev/null)" ]]; then
  mkdir -p "$ROOT_DIR/frontend/dist"
  touch "$ROOT_DIR/frontend/dist/.keep"
  CREATED_PLACEHOLDER=1
fi

BINDINGS_ARGS=(-ts -i -d frontend/bindings -clean=true .)
if [[ "$(uname -s)" == "Linux" ]]; then
  if ! command -v pkg-config >/dev/null 2>&1 || ! pkg-config --exists gtk4 webkitgtk-6.0 2>/dev/null; then
    echo "==> GTK4/WebKitGTK headers not found; generating bindings with purego tag"
    CGO_ENABLED=0 wails3 generate bindings -f "-tags purego" "${BINDINGS_ARGS[@]}"
  else
    wails3 generate bindings "${BINDINGS_ARGS[@]}"
  fi
else
  wails3 generate bindings "${BINDINGS_ARGS[@]}"
fi

if [[ "$CREATED_PLACEHOLDER" -eq 1 ]]; then
  rm -f "$ROOT_DIR/frontend/dist/.keep"
  CREATED_PLACEHOLDER=0
fi

if [[ "${SKIP_NPM_INSTALL:-0}" == "1" ]] && [[ -d "$ROOT_DIR/frontend/node_modules" ]]; then
  echo "==> Skipping npm ci (SKIP_NPM_INSTALL=1)"
else
  npm --prefix "$ROOT_DIR/frontend" ci
fi

npm --prefix "$ROOT_DIR/frontend" run build
