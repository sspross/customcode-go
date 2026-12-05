#!/bin/sh
set -eu

GO_LICENSES="${GO_LICENSES:-github.com/google/go-licenses/v2@v2.0.1}"
ALLOWED_LICENSES="MIT,BSD-2-Clause,BSD-3-Clause,Apache-2.0,ISC,MPL-2.0"
PLATFORMS="linux/amd64 linux/arm64 darwin/amd64 darwin/arm64"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

usage() {
	echo "usage: licenses.sh check | notices <file>" >&2
	exit 2
}

[ "$#" -ge 1 ] || usage
mode="$1"

module="$(go list -m)"
work_dir="$(mktemp -d)"
trap 'rm -rf "$work_dir"' EXIT

GOBIN="$work_dir/bin" go install "$GO_LICENSES"
go_licenses="$work_dir/bin/go-licenses"

case "$mode" in
check)
	failed=0
	for platform in $PLATFORMS; do
		echo "licence check for $platform"
		GOOS="${platform%/*}" GOARCH="${platform#*/}" "$go_licenses" check ./... \
			--ignore "$module" --allowed_licenses="$ALLOWED_LICENSES" || failed=1
	done
	if [ -f web/package-lock.json ]; then
		echo "licence check for the SPA bundle"
		go run ./internal/tools/npmlicense "$ALLOWED_LICENSES" web || failed=1
	fi
	exit "$failed"
	;;
notices)
	[ "$#" -eq 2 ] || usage
	notices_file="$2"
	for platform in $PLATFORMS; do
		GOOS="${platform%/*}" GOARCH="${platform#*/}" "$go_licenses" report ./... \
			--ignore "$module" --template "$SCRIPT_DIR/licenses-report.tpl" >>"$work_dir/rows"
	done
	LC_ALL=C sort -u "$work_dir/rows" | awk -F '\t' '!seen[$4]++' >"$work_dir/sorted"
	{
		echo "Third-party notices"
		echo
		echo "The release binaries contain the following third-party modules."
		while IFS="$(printf '\t')" read -r name version license path; do
			if [ "$license" = "Unknown" ] || [ ! -f "$path" ]; then
				echo "no identifiable licence for $name" >&2
				exit 1
			fi
			echo
			echo "================================================================================"
			echo "$name $version ($license)"
			echo "================================================================================"
			echo
			cat "$path"
		done <"$work_dir/sorted"
	} >"$work_dir/notices"
	mv "$work_dir/notices" "$notices_file"
	;;
*)
	usage
	;;
esac
