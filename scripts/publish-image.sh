#!/bin/sh
set -eu

DOCKER="${DOCKER:-docker}"
DIST_DIR="${DIST_DIR:-dist}"
PLATFORMS="linux/amd64,linux/arm64"
BINARIES="customcode-linux-amd64 customcode-linux-arm64"

[ "$#" -eq 1 ] || {
	echo "usage: publish-image.sh <tag>" >&2
	exit 2
}
[ -n "${IMAGE:-}" ] || {
	echo "IMAGE is not set: the image name without a tag, such as ghcr.io/<owner>/<name>" >&2
	exit 2
}
tag="$1"
version="${tag#v}"
if [ "$version" = "$tag" ] ||
	! printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$'; then
	echo "not a version tag: $tag" >&2
	exit 2
fi

for binary in $BINARIES; do
	if [ ! -s "$DIST_DIR/$binary" ]; then
		echo "missing release binary: $DIST_DIR/$binary" >&2
		exit 1
	fi
done

set -- buildx build --platform "$PLATFORMS" --file Dockerfile --provenance=false \
	--build-arg "VERSION=$version" --tag "$IMAGE:$version"
case "$version" in
*-*) ;;
*)
	minor_line="${version%.*}"
	set -- "$@" --tag "$IMAGE:$minor_line" --tag "$IMAGE:latest"
	;;
esac
if [ -n "${DIGEST_FILE:-}" ]; then
	set -- "$@" --iidfile "$DIGEST_FILE"
fi

"$DOCKER" "$@" --push "$DIST_DIR"
