#!/usr/bin/env bash
# Cross-compiles the ReceiptEdit CLI into dist/ for Linux, macOS and Windows
# (amd64 and arm64), packs each build the same way as .goreleaser.yaml
# (tar.gz, zip for Windows, files at the archive root) and writes
# dist/checksums.txt (SHA-256).
#
# Usage: scripts/build.sh [version]     (default 1.0.0)
set -euo pipefail

VERSION="${1:-1.0.0}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST="$ROOT/dist"
NAME="receiptedit"
TARGETS="linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64"

cd "$ROOT"
mkdir -p "$DIST"

if tar --version 2>/dev/null | grep -q bsdtar; then
  TAR_OWNER=(--uid 0 --gid 0 --uname root --gname root)
else
  TAR_OWNER=(--owner=0 --group=0 --numeric-owner)
fi
# No macOS resource fork files (._*) in the archives.
export COPYFILE_DISABLE=1

if command -v sha256sum >/dev/null 2>&1; then
  SHA=(sha256sum)
else
  SHA=(shasum -a 256)
fi

ARCHIVES=()
for target in $TARGETS; do
  os="${target%/*}"
  arch="${target#*/}"
  stage="$DIST/${NAME}_${os}_${arch}"
  mkdir -p "$stage"
  bin="$NAME"
  [ "$os" = "windows" ] && bin="$NAME.exe"
  echo "building $os/$arch"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
    -ldflags "-s -w -X main.version=$VERSION" \
    -o "$stage/$bin" ./cmd/receiptedit
  cp LICENSE README.md CHANGELOG.md "$stage/"

  base="${NAME}_${VERSION}_${os}_${arch}"
  if [ "$os" = "windows" ]; then
    archive="$base.zip"
    # -FS keeps the zip in step with the file list, so a rebuild never
    # leaves old entries behind.
    (cd "$stage" && zip -q -X -FS "$DIST/$archive" "$bin" LICENSE README.md CHANGELOG.md)
  else
    archive="$base.tar.gz"
    tar "${TAR_OWNER[@]}" -C "$stage" -czf "$DIST/$archive" "$bin" LICENSE README.md CHANGELOG.md
  fi
  ARCHIVES+=("$archive")
done

(cd "$DIST" && "${SHA[@]}" "${ARCHIVES[@]}" > checksums.txt)
echo
echo "dist/checksums.txt:"
cat "$DIST/checksums.txt"
