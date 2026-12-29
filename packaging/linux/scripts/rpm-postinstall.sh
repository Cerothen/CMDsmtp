#!/bin/sh
# $1 is how many versions are installed then: 1 for a new package, 2 for an update.
if [ "$1" = 1 ]; then exec /usr/lib/cmdsmtp/setup.sh installed; else exec /usr/lib/cmdsmtp/setup.sh updated; fi
