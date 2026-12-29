#!/usr/bin/env bash
# Publishes dist/ as the release v$VERSION, with the notes in $NOTES. PREVIEW=true marks a pre-release.
set -euo pipefail
cd "$(dirname "$0")/../.."
(cd dist && rm -f SHA256SUMS && sha256sum -- * > SHA256SUMS)
kind=(--latest)
[ "$PREVIEW" != true ] || kind=(--prerelease)
# gh keeps it a draft until every file is there, so nobody finds half a release.
gh release create "v$VERSION" dist/* --target "$GITHUB_SHA" --title "CMDsmtp v$VERSION" --notes-file "$NOTES" "${kind[@]}"
