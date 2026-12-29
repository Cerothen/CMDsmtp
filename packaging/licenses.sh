#!/bin/sh
# Prints the licenses of the libraries in the program: "go" for those of the relay, "npm" for those of the web
# interface, whose packages must be installed. Without either, both.
set -eu
cd "$(dirname "$0")/.."

text() { # title, folder
	printf '\n## %s\n' "$1"
	find "$2" -maxdepth 1 -type f \( -iname 'license*' -o -iname 'licence*' -o -iname 'copying*' -o -iname 'notice*' -o -iname 'patents' \) | sort | while read -r f; do
		printf '\n````text\n'
		cat "$f"
		printf '\n````\n'
	done
}

if [ "${1:-go}" = go ]; then
	printf '# Libraries in the relay\n'
	text "Go $(go env GOVERSION)" "$(go env GOROOT)"
	for t in linux windows darwin freebsd; do
		CGO_ENABLED=0 GOOS=$t go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/cmdsmtp
	done | sort -u | while IFS='|' read -r name dir; do text "$name" "$dir"; done
fi
if [ "${1:-npm}" = npm ]; then
	printf '\n# Libraries in the web interface\n'
	(cd web && npm ls --omit=dev --all --parseable --long | tail -n +2) | sort -u | while IFS=: read -r dir name _; do text "$name" "$dir"; done
fi
