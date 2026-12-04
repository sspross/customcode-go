#!/bin/sh
# with-lock.sh <lock directory> <command...>: runs the command while holding the lock,
# so two builds of one checkout never write the same build output at the same time.
# A lock whose holder no longer runs (a killed build) is taken over.
set -eu

lock=$1
shift

until mkdir "$lock" 2>/dev/null; do
	holder=$(cat "$lock/pid" 2>/dev/null || true)
	if [ -n "$holder" ] && ! kill -0 "$holder" 2>/dev/null; then
		abandoned="$lock.abandoned.$$"
		if mv "$lock" "$abandoned" 2>/dev/null; then
			rm -rf "$abandoned"
		fi
		continue
	fi
	sleep 1
done
echo "$$" >"$lock/pid"
trap 'rm -rf "$lock"' EXIT
trap 'exit 1' HUP INT TERM

"$@"
