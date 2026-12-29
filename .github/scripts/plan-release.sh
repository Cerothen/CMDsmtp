#!/usr/bin/env bash
# Says what the workflow Release has to do, as lines for GITHUB_OUTPUT: version (empty: nothing), publish, preview, notes.
set -euo pipefail
cd "$(dirname "$0")/../.."
format='^v[0-9]{4}\.[0-9]{2}\.[0-9]{2}\.[0-9]{4}$'
now=v$(date -u +%Y.%m.%d.%H%M)
newest=
for f in docs/releases/v*.md; do
  [ -f "$f" ] || continue
  tag=$(basename "$f" .md)
  [[ $tag =~ $format ]] || { echo "$f isn't named like v2026.12.29.0318.md" >&2; exit 1; }
  newest=$tag # the shell sorts them, and the names sort by time
done
released() { git rev-parse -q --verify "refs/tags/$1" >/dev/null; }

tag=$now publish=false preview=false notes=
[ -z "$newest" ] || notes=docs/releases/$newest.md
if [ "${GITHUB_EVENT_NAME:-}" = push ]; then
  publish=true
  if [ "$GITHUB_REF" = refs/heads/main ]; then
    [ -n "$notes" ] || { echo "docs/releases/ has no notes for a release" >&2; exit 1; }
    ! released "$tag" || { echo "$tag exists already; run this again in a minute" >&2; exit 1; }
  else
    preview=true tag=$newest
    if [ -z "$tag" ] || released "$tag"; then tag='' publish=false; fi # only older notes were edited
  fi
fi
printf 'version=%s\npublish=%s\npreview=%s\nnotes=%s\n' "${tag#v}" "$publish" "$preview" "$notes"
