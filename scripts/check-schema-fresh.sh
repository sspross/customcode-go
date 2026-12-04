#!/bin/sh
set -eu

go_types=$1
typescript_types=$2
document=api/openapi.json
make_command=${MAKE:-make}
cd -- "$(dirname -- "$0")/.."
work_directory=$(mktemp -d)
trap 'rm -rf "$work_directory"' EXIT

"$make_command" --no-print-directory schema \
	API_GO_TYPES="$work_directory/types.gen.go" \
	API_TS_TYPES="$work_directory/schema.d.ts" >"$work_directory/schema.log" 2>&1 || {
	cat "$work_directory/schema.log" >&2
	exit 1
}

status=0
compare() {
	if ! diff -u "$2" "$1"; then
		echo "$1 is not what $document generates: run make schema" >&2
		status=1
	fi
}
compare "$go_types" "$work_directory/types.gen.go"
compare "$typescript_types" "$work_directory/schema.d.ts"
exit $status
