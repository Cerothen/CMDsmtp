#!/usr/bin/env bash
# Builds every supported system into dist/, with checksums. The web interface must be built already.
# Usage: build-all.sh [version]
set -euo pipefail
cd "$(dirname "$0")/../.."
[ -f web/dist/index.html ] || { echo "Run \"npm run build\" in web/ first." >&2; exit 1; }
rm -rf dist && mkdir dist
for target in linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 freebsd/amd64; do
  os=${target%/*} arch=${target#*/}
  file=dist/cmdsmtp-$os-$arch
  [ "$os" != windows ] || file+=.exe
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=${1:-}" -o "$file" ./cmd/cmdsmtp
done
(cd dist && sha256sum cmdsmtp-* > checksums.txt)
ls -l dist
