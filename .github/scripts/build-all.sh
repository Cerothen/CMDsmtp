#!/usr/bin/env bash
# Builds the files of a release into dist/: archives for every system, Linux packages, and SHA256SUMS. The web interface
# must be built already. The names are what installed programs look for (internal/updater/release.go and package.go).
# Usage: build-all.sh [version]; without one, the time is the version.
set -euo pipefail
cd "$(dirname "$0")/../.."
[ -f web/dist/index.html ] || { echo "Run \"npm run build\" in web/ first." >&2; exit 1; }
version=${1:-$(date -u +%Y.%m.%d.%H%M)}
[[ $version =~ ^[0-9]{4}\.[0-9]{2}\.[0-9]{2}\.[0-9]{4}$ ]] || { echo "\"$version\" isn't a version such as 2026.12.29.0318" >&2; exit 1; }
rm -rf dist && mkdir dist
work=$(mktemp -d "$PWD/.build-XXXXXX")
trap 'rm -rf "$work"' EXIT
packaging/licenses.sh > "$work/THIRD_PARTY_LICENSES.md"
for target in linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 freebsd/amd64; do
  os=${target%/*} arch=${target#*/} dir=$work/$os-$arch name=cmdsmtp-$version-$os-$arch program=cmdsmtp
  [ "$os" != windows ] || program+=.exe
  mkdir "$dir"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$dir/$program" ./cmd/cmdsmtp
  cp LICENSE README.md "$work/THIRD_PARTY_LICENSES.md" "$dir"
  if [ "$os" = windows ]; then
    (cd "$dir" && zip -q "$OLDPWD/dist/$name.zip" ./*)
  else
    tar -C "$dir" --owner=0 --group=0 -czf "dist/$name.tar.gz" "$program" LICENSE README.md THIRD_PARTY_LICENSES.md
  fi
done
for arch in amd64 arm64; do
  go run -C packaging/linuxpkg . -root ../.. -bin "$work/linux-$arch/cmdsmtp" -licenses "$work/THIRD_PARTY_LICENSES.md" -arch "$arch" -version "$version" -out dist
done
(cd dist && sha256sum -- * > SHA256SUMS)
ls -l dist
