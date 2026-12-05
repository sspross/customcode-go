#!/bin/sh
# Builds the Outpost of an older release and lets it upgrade against the server of this checkout.
# FROZEN_OUTPOST_TAG names that release; empty means no release carries the upgrade yet.
# FROZEN_OUTPOST_VERSION overrides the version that Outpost reports, for a ref that is not a release tag.
set -eu

tag="${FROZEN_OUTPOST_TAG:-}"
if [ -z "$tag" ]; then
	echo "FROZEN_OUTPOST_TAG is empty: no release carries the Outpost upgrade yet, nothing to run."
	exit 0
fi

module="github.com/sspross/customcode-go"
version_of_this_checkout="999.0.0"
root="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

mkdir "$work/source"
git -C "$root" archive "$tag" | tar -x -C "$work/source"
(cd "$work/source" && go build -ldflags "-X $module/internal/version.Version=${FROZEN_OUTPOST_VERSION:-${tag#v}}" -o "$work/outpost" ./cmd/outpost)

cd "$root"
make outpost.builds VERSION="$version_of_this_checkout"
CUSTOMCODE_FROZEN_OUTPOST="$work/outpost" go test -count=1 -tags outposts \
	-ldflags "-X $module/internal/version.Version=$version_of_this_checkout" \
	-run TestAnOutpostBuiltFromTheFrozenReleaseInstallsTheBuildOfThisServer -v ./internal/upgradefreeze/
