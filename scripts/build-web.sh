#!/bin/sh
# Builds the SPA beside the published bundle and replaces internal/web/dist only when
# the build differs. A build that changes nothing never touches the directory, so a
# compile with the spa tag that runs at the same time always finds a whole bundle,
# and several builds of one checkout may run side by side.
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
published="$root/internal/web/dist"
work_directory="$root/web/node_modules/.cache/customcode-web-build"

if [ "${1:-}" = publish ]; then
	fresh=$2
	retired=$3
	if [ -d "$published" ] && diff -r -q "$published" "$fresh/dist" >/dev/null; then
		exit 0
	fi
	if [ -d "$published" ]; then
		mv "$published" "$retired/dist"
	fi
	mv "$fresh/dist" "$published"
	exit 0
fi

mkdir -p "$work_directory"
fresh=$(mktemp -d "$work_directory/fresh.XXXXXX")
retired=$(mktemp -d "$work_directory/retired.XXXXXX")
trap 'rm -rf "$fresh" "$retired"' EXIT
trap 'exit 1' HUP INT TERM

(cd "$root/web" && vite build --bypass-lock --outDir "$fresh/dist" --emptyOutDir)
sh "$root/scripts/with-lock.sh" "$work_directory/publishing" sh "$0" publish "$fresh" "$retired"
