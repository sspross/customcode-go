#!/bin/sh
set -eu

GH="${GH:-gh}"
DIST_DIR="${DIST_DIR:-dist}"
CHANGELOG="${CHANGELOG:-CHANGELOG.md}"
ASSETS="outpost-linux-amd64 outpost-linux-arm64 outpost-darwin-amd64 outpost-darwin-arm64
customcode-linux-amd64 customcode-linux-arm64 customcode-darwin-amd64 customcode-darwin-arm64
SHA256SUMS install.sh sbom.cdx.json THIRD_PARTY_NOTICES"

[ "$#" -eq 1 ] || {
	echo "usage: publish-release.sh <tag>" >&2
	exit 2
}
tag="$1"
version="${tag#v}"
if [ "$version" = "$tag" ] || [ -z "$version" ]; then
	echo "not a version tag: $tag" >&2
	exit 2
fi

work_dir="$(mktemp -d)"
trap 'rm -rf "$work_dir"' EXIT
notes_file="$work_dir/release-notes.md"
go run ./internal/tools/releasenotes "$version" "$CHANGELOG" >"$notes_file"

set -- release create "$tag" --verify-tag --title "$tag" --notes-file "$notes_file"
case "$version" in
*-*) set -- "$@" --prerelease ;;
esac
for asset in $ASSETS; do
	if [ ! -s "$DIST_DIR/$asset" ]; then
		echo "missing release asset: $DIST_DIR/$asset" >&2
		exit 1
	fi
	set -- "$@" "$DIST_DIR/$asset"
done

"$GH" "$@"
