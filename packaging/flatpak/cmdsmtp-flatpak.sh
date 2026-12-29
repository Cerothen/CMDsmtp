#!/bin/sh
# flatpak run io.github.cerothen.CMDsmtp            runs CMDsmtp until Ctrl+C
# flatpak run io.github.cerothen.CMDsmtp --open     starts it in the background if needed and opens the web interface
# flatpak run io.github.cerothen.CMDsmtp <command>  any other command, see --help
bin=${CMDSMTP:-/app/bin/cmdsmtp}
data=${XDG_DATA_HOME:-$HOME/.local/share}/cmdsmtp

case "${1:-}" in
"")
	exec "$bin" run --data-dir "$data" --smtp-bind 0.0.0.0:2525
	;;
--open)
	if ! "$bin" healthcheck --data-dir "$data" 2>/dev/null; then
		nohup "$bin" run --data-dir "$data" --smtp-bind 0.0.0.0:2525 --log-file cmdsmtp.log >/dev/null 2>&1 &
		for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do
			sleep 1
			"$bin" healthcheck --data-dir "$data" 2>/dev/null && break
		done
	fi
	[ ! -f "$data/initial-password.txt" ] || xdg-open "$data/initial-password.txt"
	exec xdg-open http://localhost:8025
	;;
-*)
	exec "$bin" "$@"
	;;
*)
	command=$1
	shift
	exec "$bin" "$command" --data-dir "$data" "$@"
	;;
esac
