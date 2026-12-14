#!/bin/sh
# Build HelloSplit for this machine, or for every platform with "all".
#   ./build.sh          builds ./hellosplit for this machine
#   ./build.sh all      builds every platform into ./dist
# Needs Go 1.27 or newer. (Release archives are made by GoReleaser in CI; see RELEASING.md.)
set -e
cd "$(dirname "$0")"
go vet ./...
go test -count=1 ./...
if [ "$1" = "all" ]; then
  mkdir -p dist
  for t in windows/amd64/hellosplit-windows-amd64.exe windows/arm64/hellosplit-windows-arm64.exe \
           darwin/amd64/hellosplit-macos-intel darwin/arm64/hellosplit-macos-apple-silicon \
           linux/amd64/hellosplit-linux-amd64 linux/arm64/hellosplit-linux-arm64; do
    os=${t%%/*}; rest=${t#*/}; arch=${rest%%/*}; out=${rest#*/}
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false -ldflags "-s -w" -o "dist/$out" .
    echo "$os/$arch -> dist/$out"
  done
else
  CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w" -o hellosplit .
  echo "built ./hellosplit"
fi
