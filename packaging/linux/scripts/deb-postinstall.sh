#!/bin/sh
# $2 is the version before. After "apt remove" and a new install it is there too, but the folder for updates isn't.
[ "$1" = configure ] || exit 0
if [ -z "$2" ] || { [ -d /run/systemd/system ] && [ ! -d /var/spool/cmdsmtp-update ]; }; then
	exec /usr/lib/cmdsmtp/setup.sh installed
fi
exec /usr/lib/cmdsmtp/setup.sh updated
