#!/bin/sh
# What the packages for Debian, Fedora, Arch and Alpine do besides copying files. Safe to run again.
# Usage: setup.sh installed|added|updated|removing ("added": installed, but the owner starts it, as usual on Arch)
set -e
data=/var/lib/cmdsmtp
spool=/var/spool/cmdsmtp-update
status=/var/lib/cmdsmtp-update

has_systemd() { [ -d /run/systemd/system ]; }
has_openrc() { command -v rc-service >/dev/null 2>&1; }

account() {
	if ! grep -q '^cmdsmtp:' /etc/passwd && ! getent passwd cmdsmtp >/dev/null 2>&1; then
		shell=/sbin/nologin
		[ -x "$shell" ] || shell=/usr/sbin/nologin
		if command -v useradd >/dev/null 2>&1; then
			useradd --system --user-group --no-create-home --home-dir "$data" --shell "$shell" cmdsmtp
		else # BusyBox
			addgroup -S cmdsmtp 2>/dev/null || true
			adduser -S -D -H -h "$data" -s "$shell" -G cmdsmtp cmdsmtp
		fi
	fi
	if [ ! -d "$data" ]; then
		install -d -o cmdsmtp -g cmdsmtp -m 0700 "$data"
	elif [ "$(stat -c %U "$data")" != cmdsmtp ]; then
		chown -hR cmdsmtp:cmdsmtp "$data" # copied here by hand
	fi
	if has_systemd; then # for updates from the web interface; see internal/updater/helper.go
		install -d -o root -g cmdsmtp -m 0770 "$spool"
		install -d -o root -g root -m 0755 "$status"
	fi
}

# "cmdsmtp --install" puts its units in /etc, where they win over those of the package. With the usual data folder the
# package takes over; with another one everything stays as it is.
own_install() {
	old=/etc/systemd/system/cmdsmtp.service
	[ -f "$old" ] || return 0
	run=$(sed -n 's/^ExecStart=//p' "$old" | tr -d '"')
	if [ "$run" != "/usr/local/bin/cmdsmtp run --data-dir $data" ]; then
		echo "CMDsmtp was installed with \"cmdsmtp --install\" and its own options, and that service stays in use."
		echo "To change to the package: sudo /usr/local/bin/cmdsmtp uninstall, then install the package again."
		return 1
	fi
	echo "Taking over from the CMDsmtp that was installed with \"cmdsmtp --install\". Its data stays."
	systemctl disable --now cmdsmtp.service cmdsmtp-update.path >/dev/null 2>&1 || true
	rm -f "$old" /etc/systemd/system/cmdsmtp-update.path /etc/systemd/system/cmdsmtp-update.service /usr/local/bin/cmdsmtp
	took_over=1
}

welcome() {
	echo "CMDsmtp: open https://<this computer>:8025 and sign in as admin. The browser warns once, because the certificate is self-signed."
	if [ -f "$data/config.yaml" ] && [ ! -f "$data/initial-password.txt" ]; then return 0; fi
	echo "The first password: sudo cat $data/initial-password.txt"
}

took_over=
case "$1" in
installed | added | updated)
	account
	if has_systemd; then
		own_install || exit 0
		systemctl daemon-reload || true
		systemctl enable --now cmdsmtp-update.path >/dev/null 2>&1 || true
		if [ "$1" = installed ] || [ -n "$took_over" ]; then
			systemctl enable cmdsmtp.service >/dev/null 2>&1 || true
			systemctl restart cmdsmtp.service || true
		else
			systemctl try-restart cmdsmtp.service || true
		fi
	elif has_openrc; then
		if [ "$1" = updated ]; then
			rc-service --ifstarted cmdsmtp restart || true
		else
			rc-update add cmdsmtp default >/dev/null 2>&1 || true
			rc-service cmdsmtp start || true
		fi
	fi
	[ "$1" != added ] || [ -n "$took_over" ] || echo "Start CMDsmtp now and with the computer: sudo systemctl enable --now cmdsmtp"
	[ "$1" = updated ] || welcome
	;;
removing)
	if has_systemd; then
		systemctl disable --now cmdsmtp.service cmdsmtp-update.path >/dev/null 2>&1 || true
	elif has_openrc; then
		rc-service --ifstarted cmdsmtp stop || true
		rc-update del cmdsmtp default >/dev/null 2>&1 || true
	fi
	rm -rf "$spool" "$status"
	echo "The data stays in $data."
	;;
esac
