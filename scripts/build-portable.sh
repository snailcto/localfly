#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# Cross-compile without a C toolchain. Arguments: OS ARCH, or no args for all.
VERSION="${VERSION:-1.0.0}"
mkdir -p dist
go mod download all
go run scripts/notices.go dist/THIRD_PARTY_NOTICES.txt

build_target() {
  local target_os="$1" target_arch="$2" suffix=""
  case "$target_os/$target_arch" in
    windows/amd64|windows/arm64|linux/amd64|linux/arm64) ;;
    *) echo "Unsupported portable target: $target_os/$target_arch" >&2; exit 1 ;;
  esac
  if [ "$target_os" = windows ]; then suffix=.exe; fi
  local target_dir="dist/LocalFly-$VERSION-$target_os-$target_arch"
  mkdir -p "$target_dir"
  CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" \
    go build -trimpath -ldflags="-s -w" -o "$target_dir/localfly$suffix" .
  go run scripts/verify-binary.go "$target_dir/localfly$suffix" "$target_os" "$target_arch"
  cp LICENSE README.md dist/THIRD_PARTY_NOTICES.txt "$target_dir/"
  go run scripts/archive.go "$target_dir"
  echo "Ready: $target_dir.zip"
}

if [ "$#" -eq 2 ]; then
  build_target "$1" "$2"
elif [ "$#" -eq 0 ]; then
  for target_os in windows linux; do
    for target_arch in amd64 arm64; do build_target "$target_os" "$target_arch"; done
  done
else
  echo "Usage: $0 [windows|linux amd64|arm64]" >&2
  exit 1
fi
