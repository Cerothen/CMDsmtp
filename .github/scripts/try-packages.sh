#!/usr/bin/env bash
# Installs, starts and removes each package in dist/ on a system of its kind. Needs Docker.
set -euo pipefail
cd "$(dirname "$0")/../../dist"
try() { # image, install command, remove command
  echo "== $1"
  docker run --rm -v "$PWD:/dist:ro" "$1" sh -ec "
    $2
    grep -q '^cmdsmtp:' /etc/passwd
    [ \"\$(stat -c %U /var/lib/cmdsmtp)\" = cmdsmtp ]
    cmdsmtp version
    cmdsmtp run --data-dir /var/lib/cmdsmtp >/tmp/log 2>&1 &
    for i in 1 2 3 4 5 6 7 8 9 10; do if cmdsmtp healthcheck 2>/dev/null; then ok=1; break; fi; sleep 1; done
    [ -n \"\${ok:-}\" ] || { cat /tmp/log; exit 1; }
    kill %1 2>/dev/null || pkill cmdsmtp || true
    $3
    [ ! -e /usr/bin/cmdsmtp ]
    [ -f /var/lib/cmdsmtp/core.db ]"
}
try "${DEBIAN:-debian:13}" 'dpkg -i /dist/*_amd64.deb' 'dpkg -r cmdsmtp'
try fedora:43 'rpm -i /dist/*.x86_64.rpm' 'rpm -e cmdsmtp'
try archlinux:latest 'pacman -U --noconfirm /dist/*-x86_64.pkg.tar.zst' 'pacman -R --noconfirm cmdsmtp'
try alpine:3.22 "${ALPINE:-true}; apk add --allow-untrusted /dist/*_x86_64.apk" 'apk del cmdsmtp'
