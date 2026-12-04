#!/bin/sh
set -eu

version=${VERSION:-dev}
make_command=${MAKE:-make}
source_directory=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
work_directory=$(mktemp -d)
trap 'chmod -R u+w "$work_directory" 2>/dev/null; rm -rf "$work_directory"' EXIT

first_checkout=$work_directory/first/customcode-go
second_checkout=$work_directory/second-with-a-longer-path/nested/checkout

build_copy() {
	checkout=$1
	build_cache=$2
	mkdir -p "$checkout" "$build_cache"
	(cd "$source_directory" && tar -cf - \
		--exclude=./.git --exclude=./bin --exclude=./dist --exclude=./internal/web/dist \
		--exclude=./internal/outpostdist/builds --exclude=node_modules .) |
		(cd "$checkout" && tar -xf -)
	GOCACHE=$build_cache "$make_command" -C "$checkout" dist \
		VERSION="$version" DIST_DIR="$checkout/dist" >"$checkout.log" 2>&1 || {
		cat "$checkout.log" >&2
		exit 1
	}
}

build_copy "$first_checkout" "$work_directory/first-build-cache"
build_copy "$second_checkout" "$work_directory/second-build-cache"

if ! cmp -s "$first_checkout/dist/SHA256SUMS" "$second_checkout/dist/SHA256SUMS"; then
	echo "not reproducible: the two builds differ" >&2
	diff "$first_checkout/dist/SHA256SUMS" "$second_checkout/dist/SHA256SUMS" >&2 || true
	exit 1
fi

cat "$first_checkout/dist/SHA256SUMS"
echo "reproducible: two builds of version $version from different directories are identical"
