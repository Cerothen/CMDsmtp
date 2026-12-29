#!/usr/bin/env bash
# Builds the files of a release into dist/: the program for every system, Linux packages, the licenses, and SHA256SUMS.
# The web interface must be built already. The names are what installed programs look for (internal/updater/release.go
# and package.go).
set -euo pipefail
cd "$(dirname "$0")/../.."
[ -f web/dist/index.html ] || { echo "Run \"npm run build\" in web/ first." >&2; exit 1; }
version=${1:-$(date -u +%Y.%m.%d.%H%M)}
[[ $version =~ ^[0-9]{4}\.[0-9]{2}\.[0-9]{2}\.[0-9]{4}$ ]] || { echo "\"$version\" isn't a version such as 2026.12.29.0318" >&2; exit 1; }
rm -rf dist && mkdir dist
packaging/licenses.sh > dist/THIRD_PARTY_LICENSES.md
cp LICENSE dist/
for target in linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 freebsd/amd64; do
  os=${target%/*} arch=${target#*/}
  file=dist/cmdsmtp-$version-$os-$arch
  [ "$os" != windows ] || file+=.exe
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$file" ./cmd/cmdsmtp
done
for arch in amd64 arm64; do
  go run -C packaging/linuxpkg . -root ../.. -bin "dist/cmdsmtp-$version-linux-$arch" -licenses dist/THIRD_PARTY_LICENSES.md -arch "$arch" -version "$version" -out dist
done
(cd dist && sha256sum -- * > SHA256SUMS)
ls -l dist
