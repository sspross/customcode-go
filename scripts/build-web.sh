#!/bin/sh
# Builds the SPA beside the published bundle and replaces internal/web/dist only when
# the build differs. A build that changes nothing never touches the directory, so a
# compile with the spa tag that runs at the same time always finds a whole bundle.
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
published="$root/internal/web/dist"
work_directory="$root/web/node_modules/.cache/customcode-web-build"
mkdir -p "$work_directory"
fresh=$(mktemp -d "$work_directory/fresh.XXXXXX")
retired=$(mktemp -d "$work_directory/retired.XXXXXX")
trap 'rm -rf "$fresh" "$retired"' EXIT

(cd "$root/web" && vite build --outDir "$fresh/dist" --emptyOutDir)

if [ -d "$published" ] && diff -r -q "$published" "$fresh/dist" >/dev/null; then
	exit 0
fi
if [ -d "$published" ]; then
	mv "$published" "$retired/dist"
fi
mv "$fresh/dist" "$published"
